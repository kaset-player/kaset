// Package rooms implements the listening Rooms screen view model, lobby/join/create workflow,
// Syncplay local-track markers, external media approval, Events log, and 50-message Chat with unread badges.
package rooms

import (
	"context"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
	"github.com/kaset-player/kaset/internal/gui/ui/sidepanel"
)

const maxChatMessages = 50

// QueueTrackRow pairs a room track with its local Syncplay match status.
type QueueTrackRow struct {
	EntryID        string
	Video          string
	Title          string
	Artist         string
	Active         bool
	LocalMatched   bool
	ProbableMatch  bool
	CandidateID    string
	CandidateTitle string
	Descriptor     *room.LocalDescriptor
}

// MemberRow represents one connected member in the room with effective permissions.
type MemberRow struct {
	ID         string
	Username   string
	Owner      bool
	CanAdd     bool
	CanControl bool
	CanKick    bool
}

// State holds the observable Rooms screen state.
type State struct {
	Servers        []app.RoomServer
	SelectedServer string
	Username       string
	Lobby          []app.RoomListing
	LoadingLobby   bool

	Connected       bool
	Connecting      bool
	RoomName        string
	Invite          string
	RoomState       app.RoomState
	TrackRows       []QueueTrackRow
	Members         []MemberRow
	Events          []string
	Chat            []app.ChatMessage
	UnreadChat      int
	PendingExternal string
	Status          string
}

// ViewModel coordinates room lobby discovery, active room sync, chat unread tracking,
// external link approval, and local-track match confirmation.
type ViewModel struct {
	br       *bridge.Bridge
	ctrl     *bridge.Controller
	sideVM   *sidepanel.ViewModel
	onUnread func(int)
	onExtURL func(string)

	mu            sync.Mutex
	sessionID     int
	sessionCancel context.CancelFunc
	sessionDone   chan struct{}
	volumeCh      chan int
	videoCh       chan bool
	approvalsCh   chan string

	screenVisible  bool
	chatTabVisible bool
	chatSeeded     bool
	chatReadID     uint64
	chatLatestID   uint64
	peerWarned     bool
	approvedExt    string
	promptedExt    string

	state     State
	listeners []func(State)
}

// NewViewModel creates a Rooms ViewModel wired to br, ctrl, and sideVM.
func NewViewModel(
	br *bridge.Bridge,
	ctrl *bridge.Controller,
	sideVM *sidepanel.ViewModel,
	onUnread func(int),
	onExternalPrompt func(string),
) *ViewModel {
	return &ViewModel{
		br:       br,
		ctrl:     ctrl,
		sideVM:   sideVM,
		onUnread: onUnread,
		onExtURL: onExternalPrompt,
	}
}

// State returns a snapshot of the Rooms screen state.
func (vm *ViewModel) State() State {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	return cloneState(vm.state)
}

// Subscribe registers fn for Rooms state updates on the UI thread.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := cloneState(vm.state)
	vm.mu.Unlock()
	fn(cur)
}

func cloneState(s State) State {
	s.Servers = slices.Clone(s.Servers)
	s.Lobby = slices.Clone(s.Lobby)
	s.TrackRows = slices.Clone(s.TrackRows)
	s.Members = slices.Clone(s.Members)
	s.Events = slices.Clone(s.Events)
	s.Chat = slices.Clone(s.Chat)
	return s
}

func (vm *ViewModel) emit() {
	vm.mu.Lock()
	snap := cloneState(vm.state)
	unread := snap.UnreadChat
	subs := slices.Clone(vm.listeners)
	vm.mu.Unlock()
	vm.br.UI(func() {
		if vm.onUnread != nil {
			vm.onUnread(unread)
		}
		for _, fn := range subs {
			fn(snap)
		}
	})
}

// SetChatVisible updates whether the user is currently viewing the Rooms Chat tab,
// clearing unread counters when visible.
func (vm *ViewModel) SetChatVisible(roomsScreenActive, chatTabActive bool) {
	vm.mu.Lock()
	vm.screenVisible = roomsScreenActive
	vm.chatTabVisible = chatTabActive
	changed := false
	if roomsScreenActive && chatTabActive && vm.state.UnreadChat > 0 {
		vm.chatReadID = vm.chatLatestID
		vm.state.UnreadChat = 0
		changed = true
	}
	vm.mu.Unlock()
	if changed {
		vm.emit()
	}
}

// RefreshServers reloads saved room server profiles from config.
func (vm *ViewModel) RefreshServers() {
	if vm.br == nil || vm.br.Service() == nil {
		return
	}
	vm.br.Go(func(_ context.Context) {
		servers, err := vm.br.Service().RoomServers()
		vm.mu.Lock()
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.Servers = servers
			if vm.state.SelectedServer == "" && len(servers) > 0 {
				vm.state.SelectedServer = servers[0].URL
				vm.state.Username = servers[0].Username
			}
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveServer saves a room server profile and refreshes the lobby list.
func (vm *ViewModel) SaveServer(rawURL, name, username string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		err := vm.br.Service().SaveRoomServer(ctx, app.RoomServer{
			URL:      rawURL,
			Name:     strings.TrimSpace(name),
			Username: strings.TrimSpace(username),
		})
		if err != nil {
			vm.appendEvent(err.Error())
			return
		}
		servers, _ := vm.br.Service().RoomServers()
		vm.mu.Lock()
		vm.state.Servers = servers
		vm.state.SelectedServer = rawURL
		if username != "" {
			vm.state.Username = strings.TrimSpace(username)
		}
		vm.mu.Unlock()
		vm.emit()
		vm.LoadLobby(rawURL)
	})
}

// LoadLobby queries the room directory of serverURL.
func (vm *ViewModel) LoadLobby(serverURL string) {
	serverURL = strings.TrimSpace(serverURL)
	if serverURL == "" {
		return
	}
	vm.mu.Lock()
	vm.state.SelectedServer = serverURL
	for _, s := range vm.state.Servers {
		if s.URL == serverURL && vm.state.Username == "" && s.Username != "" {
			vm.state.Username = s.Username
		}
	}
	vm.state.LoadingLobby = true
	vm.state.Status = i18n.T("tui.room_loading")
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		list, err := vm.br.Service().ListRooms(ctx, serverURL)
		vm.mu.Lock()
		vm.state.LoadingLobby = false
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.Lobby = list
			vm.state.Status = ""
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// CreateAndJoin opens a new room on serverURL and begins synchronized playback.
func (vm *ViewModel) CreateAndJoin(serverURL, roomName, username, password, creationKey string, everyoneAdd, everyoneControl bool) {
	serverURL = strings.TrimSpace(serverURL)
	roomName = strings.TrimSpace(roomName)
	username = strings.TrimSpace(username)
	if serverURL == "" || roomName == "" || username == "" {
		return
	}
	vm.startSession(roomName, serverURL, username, func(ctx context.Context, session *app.RoomSession) (string, error) {
		return session.CreateRoom(ctx, serverURL, roomName, username, password, creationKey, everyoneAdd, everyoneControl)
	})
}

// EnterListedRoom joins an advertised room from the lobby.
func (vm *ViewModel) EnterListedRoom(serverURL string, entry app.RoomListing, username, password string) {
	serverURL = strings.TrimSpace(serverURL)
	username = strings.TrimSpace(username)
	if serverURL == "" || entry.ID == "" || username == "" {
		return
	}
	vm.startSession(entry.Name, serverURL, username, func(ctx context.Context, session *app.RoomSession) (string, error) {
		return session.EnterRoom(ctx, serverURL, entry.ID, username, password)
	})
}

// JoinInvite joins a room directly via its full `https://...#token` invitation link.
func (vm *ViewModel) JoinInvite(invite string) {
	invite = strings.TrimSpace(invite)
	if invite == "" {
		return
	}
	vm.startSession("Room", "", "", func(_ context.Context, _ *app.RoomSession) (string, error) {
		return invite, nil
	})
}

func (vm *ViewModel) startSession(
	roomName, serverURL, username string,
	admit func(context.Context, *app.RoomSession) (string, error),
) {
	vm.mu.Lock()
	if vm.sessionDone != nil {
		select {
		case <-vm.sessionDone:
		default:
			vm.state.Status = i18n.T("tui.room_session_closing")
			vm.mu.Unlock()
			vm.emit()
			return
		}
	}
	ctx, cancel := context.WithCancel(vm.br.Context())
	vm.sessionID++
	id := vm.sessionID
	vm.sessionCancel = cancel
	done := make(chan struct{})
	vm.sessionDone = done

	vol := 70
	showVideo := false
	if vm.ctrl != nil {
		snap := vm.ctrl.Snapshot()
		vol = snap.Volume
		showVideo = snap.ShowVideo
	}
	volumeCh := make(chan int, 1)
	volumeCh <- vol
	videoCh := make(chan bool, 1)
	videoCh <- showVideo
	approvalsCh := make(chan string, 1)

	vm.volumeCh = volumeCh
	vm.videoCh = videoCh
	vm.approvalsCh = approvalsCh
	vm.chatSeeded = false
	vm.chatReadID = 0
	vm.chatLatestID = 0
	vm.peerWarned = false
	vm.approvedExt = ""
	vm.promptedExt = ""

	vm.state.Connecting = true
	vm.state.Connected = false
	vm.state.RoomName = roomName
	vm.state.Invite = ""
	vm.state.RoomState = app.RoomState{}
	vm.state.TrackRows = nil
	vm.state.Members = nil
	vm.state.Events = []string{i18n.T("tui.room_connecting")}
	vm.state.Chat = nil
	vm.state.UnreadChat = 0
	vm.state.PendingExternal = ""
	vm.state.Status = i18n.T("tui.room_connecting")
	vm.mu.Unlock()
	vm.emit()

	if serverURL != "" && username != "" {
		vm.br.Go(func(saveCtx context.Context) {
			_ = vm.br.Service().SaveRoomServer(saveCtx, app.RoomServer{URL: serverURL, Username: username})
		})
	}

	vm.br.Go(func(_ context.Context) {
		defer close(done)
		defer cancel()

		svc := vm.br.Service()
		session, err := svc.OpenRoomSession(ctx)
		if err != nil {
			vm.finishSession(id, err)
			return
		}
		defer session.Close()

		invite, err := admit(ctx, session)
		if err != nil {
			vm.finishSession(id, err)
			return
		}

		vm.mu.Lock()
		if vm.sessionID != id {
			vm.mu.Unlock()
			return
		}
		vm.state.Connecting = false
		vm.state.Connected = true
		vm.state.Invite = invite
		vm.mu.Unlock()

		if vm.ctrl != nil {
			vm.ctrl.AttachRoom(roomName, bridge.RoomHooks{
				Control:   vm.ControlPlayback,
				SetVolume: vm.pushVolume,
				SetVideo:  vm.pushVideo,
				QueueAdd:  vm.QueueTracks,
			})
		}
		vm.emit()

		events := make(chan app.RoomEvent, 32)
		readerDone := make(chan struct{})
		go func() {
			defer close(readerDone)
			for ev := range events {
				vm.handleRoomEvent(id, ev)
			}
		}()

		followErr := session.FollowEvents(ctx, invite, events, volumeCh, videoCh, approvalsCh)
		close(events)
		<-readerDone
		vm.finishSession(id, followErr)
	})
}

func (vm *ViewModel) handleRoomEvent(id int, ev app.RoomEvent) {
	switch ev.Kind {
	case app.RoomEventStatus:
		if strings.TrimSpace(ev.Status) != "" {
			vm.appendEventForSession(id, ev.Status)
		}
	case app.RoomEventState:
		vm.applyRoomSnapshot(id, ev.State)
	}
}

func (vm *ViewModel) applyRoomSnapshot(id int, rs app.RoomState) {
	svc := vm.br.Service()

	// Resolve local Syncplay markers off the UI thread before locking state.
	rows := buildTrackRows(vm.br.Context(), svc, rs)
	members := buildMemberRows(rs)

	var peerWarn string
	var updateNotice string
	var promptExternal string

	vm.mu.Lock()
	if vm.sessionID != id || !vm.state.Connected {
		vm.mu.Unlock()
		return
	}
	if !vm.peerWarned && rs.ServerVersion != "" && svc != nil {
		vm.peerWarned = true
		peerWarn = svc.PeerWarning(rs.ServerVersion)
		if notice, ok := svc.CheckUpdateNotice(vm.br.Context()); ok {
			updateNotice = notice.Text
		}
	}
	if peerWarn != "" {
		vm.pushEventLocked(peerWarn)
	}
	if updateNotice != "" {
		vm.pushEventLocked(updateNotice)
	}

	// Keep last 50 chat messages and compute unread count matching TUI rules.
	chat := rs.Chat
	if len(chat) > maxChatMessages {
		chat = chat[len(chat)-maxChatMessages:]
	}
	vm.state.Chat = slices.Clone(chat)
	if rs.SupportsChat() {
		maxID := vm.chatLatestID
		for _, m := range chat {
			if m.ID > maxID {
				maxID = m.ID
			}
		}
		if !vm.chatSeeded {
			vm.chatSeeded = true
			vm.chatReadID = maxID
			vm.chatLatestID = maxID
			vm.state.UnreadChat = 0
		} else {
			vm.chatLatestID = maxID
			if vm.screenVisible && vm.chatTabVisible {
				vm.chatReadID = maxID
				vm.state.UnreadChat = 0
			} else {
				unread := 0
				for _, m := range chat {
					if m.ID > vm.chatReadID {
						unread++
					}
				}
				vm.state.UnreadChat = unread
			}
		}
	} else {
		vm.state.UnreadChat = 0
	}

	// External media URL approval detection (never open silently!).
	if rs.Source != "" && rs.Source != vm.approvedExt && (svc == nil || !svc.IsTrustedExternalMedia(rs.Source)) {
		vm.state.PendingExternal = rs.Source
		if vm.promptedExt != rs.Source {
			vm.promptedExt = rs.Source
			promptExternal = rs.Source
		}
	} else {
		vm.state.PendingExternal = ""
	}

	vm.state.RoomState = rs
	vm.state.TrackRows = rows
	vm.state.Members = members
	roomName := vm.state.RoomName
	vm.mu.Unlock()

	if vm.ctrl != nil {
		vm.ctrl.UpdateRoomState(roomName, rs)
	}
	if vm.sideVM != nil {
		vm.sideVM.AttachRoomQueue(rs, &sidepanel.RoomQueueOps{
			Shuffle: func() { vm.ControlPlayback("shuffle", nil) },
			Clear:   func() { vm.EditQueue("") },
			Remove:  func(entryID string) { vm.EditQueue(entryID) },
		})
	}
	vm.emit()

	if promptExternal != "" && vm.onExtURL != nil {
		urlToApprove := promptExternal
		vm.br.UI(func() { vm.onExtURL(urlToApprove) })
	}
}

func buildTrackRows(ctx context.Context, svc *app.Service, rs app.RoomState) []QueueTrackRow {
	var rows []QueueTrackRow
	resolveDesc := func(desc *room.LocalDescriptor) (matched, probable bool, candID, candTitle string) {
		if desc == nil || svc == nil {
			return false, false, "", ""
		}
		m, err := svc.ResolveRoomLocalTrack(ctx, desc)
		if err != nil || m.Kind == localmedia.MatchNone {
			return false, false, "", ""
		}
		if m.Approved {
			return true, false, m.TrackID, m.CandidateTitle
		}
		return false, m.Kind == localmedia.MatchProbable, m.TrackID, m.CandidateTitle
	}

	if rs.Video != "" {
		title := rs.Title
		if title == "" {
			title = rs.Video
		}
		matched, probable, candID, candTitle := resolveDesc(rs.Local)
		rows = append(rows, QueueTrackRow{
			Video:          rs.Video,
			Title:          title,
			Artist:         rs.Artist,
			Active:         true,
			LocalMatched:   matched,
			ProbableMatch:  probable,
			CandidateID:    candID,
			CandidateTitle: candTitle,
			Descriptor:     rs.Local,
		})
	}
	for _, q := range rs.Queue {
		title := q.Title
		if title == "" {
			title = q.Video
		}
		matched, probable, candID, candTitle := resolveDesc(q.Local)
		rows = append(rows, QueueTrackRow{
			EntryID:        q.EntryID,
			Video:          q.Video,
			Title:          title,
			Artist:         q.Artist,
			Active:         false,
			LocalMatched:   matched,
			ProbableMatch:  probable,
			CandidateID:    candID,
			CandidateTitle: candTitle,
			Descriptor:     q.Local,
		})
	}
	return rows
}

func buildMemberRows(rs app.RoomState) []MemberRow {
	rows := make([]MemberRow, 0, len(rs.Members))
	for _, m := range rs.Members {
		rows = append(rows, MemberRow{
			ID:         m.ID,
			Username:   m.Username,
			Owner:      m.Owner,
			CanAdd:     m.Owner || rs.CanAppend,
			CanControl: m.Owner || rs.CanControl,
			CanKick:    rs.Owner && !m.Owner,
		})
	}
	return rows
}

func (vm *ViewModel) finishSession(id int, err error) {
	vm.mu.Lock()
	if vm.sessionID != id {
		vm.mu.Unlock()
		return
	}
	vm.sessionCancel = nil
	vm.volumeCh = nil
	vm.videoCh = nil
	vm.approvalsCh = nil
	vm.state.Connecting = false
	vm.state.Connected = false
	vm.state.Invite = ""
	vm.state.RoomState = app.RoomState{}
	vm.state.TrackRows = nil
	vm.state.Members = nil
	vm.state.UnreadChat = 0
	vm.state.PendingExternal = ""
	if err != nil && ctxErr(err) == nil {
		vm.state.Status = err.Error()
		vm.pushEventLocked(err.Error())
	} else {
		vm.state.Status = i18n.T("tui.room_left")
	}
	vm.mu.Unlock()

	if vm.ctrl != nil {
		vm.ctrl.DetachRoom()
	}
	if vm.sideVM != nil {
		vm.sideVM.DetachRoomQueue()
	}
	vm.emit()
}

func ctxErr(err error) error {
	if err == context.Canceled || err == context.DeadlineExceeded {
		return err
	}
	return nil
}

// Leave disconnects from the active room and waits briefly for membership cleanup to complete.
func (vm *ViewModel) Leave() {
	vm.mu.Lock()
	cancel := vm.sessionCancel
	done := vm.sessionDone
	vm.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}

// ApproveExternalSource approves and persists trust for rawURL, unblocking room playback of that link.
func (vm *ViewModel) ApproveExternalSource(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	vm.mu.Lock()
	vm.approvedExt = rawURL
	if vm.state.PendingExternal == rawURL {
		vm.state.PendingExternal = ""
	}
	ch := vm.approvalsCh
	vm.pushEventLocked(i18n.T("tui.room_external_approved"))
	vm.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
		}
		ch <- rawURL
	}
	vm.emit()
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().TrustExternalMedia(ctx, rawURL); err != nil {
			vm.appendEvent(err.Error())
		}
	})
}

// ApproveProbableLocalMatch saves user confirmation for a probable Syncplay local match.
func (vm *ViewModel) ApproveProbableLocalMatch(desc *room.LocalDescriptor, trackID string) {
	if desc == nil || trackID == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().ApproveRoomLocalMatch(ctx, desc, trackID); err != nil {
			vm.appendEvent(err.Error())
			return
		}
		vm.mu.Lock()
		id := vm.sessionID
		rs := vm.state.RoomState
		vm.mu.Unlock()
		vm.applyRoomSnapshot(id, rs)
	})
}

// ControlPlayback sends play, pause, next, previous, shuffle, or seek commands to the room.
func (vm *ViewModel) ControlPlayback(action string, position *float64) {
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" {
		return
	}
	if !rs.Owner && !rs.CanControl {
		vm.appendEvent(i18n.T("tui.room_owner_required"))
		return
	}
	if position != nil {
		clamped := math.Max(0, *position)
		position = &clamped
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().ControlRoom(ctx, invite, action, "", position); err != nil {
			vm.appendEvent(err.Error())
		}
	})
}

// QueueInput queues a video, playlist, or external media URL into the room.
func (vm *ViewModel) QueueInput(input string, isPlaylist bool) {
	input = strings.TrimSpace(input)
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" || input == "" {
		return
	}
	if !rs.Owner && !rs.CanAppend {
		vm.appendEvent(i18n.T("tui.room_add_restricted"))
		return
	}
	var after *string
	if vm.sideVM != nil {
		after = vm.sideVM.InsertAfter()
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().QueueRoom(ctx, invite, input, isPlaylist, after); err != nil {
			vm.appendEvent(err.Error())
			return
		}
		vm.appendEvent(i18n.T("tui.room_added"))
	})
}

// QueueTracks queues resolved tracks (including local tracks) into the room.
func (vm *ViewModel) QueueTracks(tracks []youtube.Result, after *string) {
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" || len(tracks) == 0 {
		return
	}
	if !rs.Owner && !rs.CanAppend {
		vm.appendEvent(i18n.T("tui.room_add_restricted"))
		return
	}
	if after == nil && vm.sideVM != nil {
		after = vm.sideVM.InsertAfter()
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().QueueRoomTracks(ctx, invite, tracks, after); err != nil {
			vm.appendEvent(err.Error())
			return
		}
		vm.appendEvent(i18n.T("tui.room_added"))
	})
}

// EditQueue removes entryID from the room queue, or clears all pending items when entryID == "".
func (vm *ViewModel) EditQueue(entryID string) {
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" {
		return
	}
	if !rs.Owner && !rs.CanControl {
		vm.appendEvent(i18n.T("tui.room_owner_required"))
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().EditRoomQueue(ctx, invite, entryID); err != nil {
			vm.appendEvent(err.Error())
		}
	})
}

// KickMember kicks memberID from the room (host only).
func (vm *ViewModel) KickMember(memberID string) {
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" || memberID == "" || !rs.Owner {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().KickRoomMember(ctx, invite, memberID); err != nil {
			vm.appendEvent(err.Error())
			return
		}
		vm.appendEvent(i18n.T("tui.room_kicked"))
	})
}

// SendChat posts a chat message to the active room.
func (vm *ViewModel) SendChat(text string) {
	text = strings.TrimSpace(text)
	vm.mu.Lock()
	invite := vm.state.Invite
	supports := vm.state.RoomState.SupportsChat()
	vm.mu.Unlock()
	if invite == "" || text == "" {
		return
	}
	if !supports {
		vm.appendEvent(i18n.T("tui.room_chat_upgrade"))
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().SendRoomChat(ctx, invite, text); err != nil {
			vm.appendEvent(err.Error())
		}
	})
}

// SavedPlaylistNames loads local/imported playlist names off the UI thread and reports them via onReady.
func (vm *ViewModel) SavedPlaylistNames(onReady func([]string)) {
	if vm.br == nil || vm.br.Service() == nil || onReady == nil {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		pls, err := vm.br.Service().Playlists(ctx)
		if err != nil {
			vm.appendEvent(err.Error())
			return
		}
		names := make([]string, 0, len(pls))
		for _, p := range pls {
			names = append(names, p.Name)
		}
		vm.br.UI(func() { onReady(names) })
	})
}

// QueueLocalPlaylist submits all tracks of a saved playlist into the active room.
func (vm *ViewModel) QueueLocalPlaylist(name string) {
	name = strings.TrimSpace(name)
	vm.mu.Lock()
	invite := vm.state.Invite
	rs := vm.state.RoomState
	vm.mu.Unlock()
	if invite == "" || name == "" {
		return
	}
	if !rs.Owner && !rs.CanAppend {
		vm.appendEvent(i18n.T("tui.room_add_restricted"))
		return
	}
	var after *string
	if vm.sideVM != nil {
		after = vm.sideVM.InsertAfter()
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().QueueLocalRoomPlaylist(ctx, invite, name, after); err != nil {
			vm.appendEvent(err.Error())
			return
		}
		vm.appendEvent(i18n.T("tui.room_added"))
	})
}

// RecordEvent appends a local informational notice to the room status & Events log.
func (vm *ViewModel) RecordEvent(msg string) {
	vm.appendEvent(msg)
}

func (vm *ViewModel) pushVolume(vol int) {
	vm.mu.Lock()
	ch := vm.volumeCh
	vm.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
		}
		ch <- vol
	}
}

func (vm *ViewModel) pushVideo(video bool) {
	vm.mu.Lock()
	ch := vm.videoCh
	vm.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
		}
		ch <- video
	}
}

func (vm *ViewModel) appendEvent(msg string) {
	vm.mu.Lock()
	vm.state.Status = msg
	vm.pushEventLocked(msg)
	vm.mu.Unlock()
	vm.emit()
}

func (vm *ViewModel) appendEventForSession(id int, msg string) {
	vm.mu.Lock()
	if vm.sessionID != id {
		vm.mu.Unlock()
		return
	}
	vm.state.Status = msg
	vm.pushEventLocked(msg)
	vm.mu.Unlock()
	vm.emit()
}

func (vm *ViewModel) pushEventLocked(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	if n := len(vm.state.Events); n > 0 && vm.state.Events[n-1] == msg {
		return
	}
	vm.state.Events = append(vm.state.Events, msg)
	if len(vm.state.Events) > 100 {
		vm.state.Events = vm.state.Events[len(vm.state.Events)-100:]
	}
}
