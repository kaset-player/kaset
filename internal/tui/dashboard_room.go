package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

type listeningRoom struct {
	showMembers       bool
	playlistOperation *roomPlaylistOperation
	playlistStatus    string
	playlistResolving bool
	playlistCanceling bool
	loadingList       bool
	connecting        bool
	chatOpen          bool
	chatStatus        string
	chatScroll        int
	chatRead          uint64
	chatLatest        uint64
	insertAfter       *string
	details           youtube.Result
	id                int
	ctx               context.Context
	cancel            context.CancelFunc
	invite            string
	volume            chan int
	video             chan bool
	approvals         chan string
	status            string
	state             app.RoomState
	server            string
	serverName        string
	username          string
	knownUsername     string
	connected         bool
	peerWarned        bool
	name              string
	list              []app.RoomListing
	busy              bool
	refreshed         time.Time
}

type roomUpdate struct {
	id    int
	state app.RoomState
}

type roomFeedback struct {
	id   int
	text string
}

type roomQueueResult struct {
	id    int
	after *string
	err   error
}

type roomExternalTrustResult struct {
	id  int
	err error
}

type roomEnded struct {
	id       int
	err      error
	creation *roomCreation
}

type roomDirectoryResult struct {
	id   int
	list []app.RoomListing
	err  error
}

type roomCreation struct {
	name, username, password   string
	everyone, everyoneControls bool
}

type roomAdmission struct {
	id           int
	invite, name string
}

type roomServersResult struct {
	id        int
	preferred string
	servers   []app.RoomServer
	err       error
}

type roomUsernameSaved struct {
	id  int
	err error
}

func (m *dashboard) roomKey(key string) (tea.Cmd, bool) {
	if m.tab == roomTab {
		if cmd, handled := m.chatKey(key); handled {
			return cmd, true
		}
		switch key {
		case "enter":
			if m.room.cancel != nil {
				return nil, true
			}
			if m.room.server == "" {
				if m.cursor < len(m.roomServers) {
					return m.connectRoomServer(m.roomServers[m.cursor]), true
				}
				m.askRoomServerAddress()
			} else if m.room.connected && m.room.username == "" {
				m.askServerUsername()
			} else if m.room.username != "" && m.cursor < len(m.room.list) && !m.room.busy {
				entry := m.room.list[m.cursor]
				if !entry.Locked {
					return m.enterListedRoom(entry, ""), true
				}
				m.prompt, m.input, m.promptSecret = i18n.T("tui.room_password_prompt"), "", true
				m.promptAction = func(password string) tea.Cmd { return m.enterListedRoom(entry, password) }
			}
			return nil, true
		case "a":
			if m.room.server == "" {
				m.askRoomServerAddress()
				return nil, true
			}
			if m.room.cancel != nil && !m.room.showMembers {
				if after, ok := m.roomInsertionPoint(); ok {
					m.prompt, m.input = i18n.T("tui.room_insert_prompt"), ""
					m.promptAction = func(input string) tea.Cmd { return m.queueRoom(input, false, after) }
				}
				return nil, true
			}
		case "i":
			if m.room.cancel != nil && !m.room.showMembers {
				if m.room.insertAfter != nil {
					m.room.insertAfter, m.room.status = nil, i18n.T("tui.room_insert_cleared")
				} else if after, ok := m.roomInsertionPoint(); ok {
					m.room.insertAfter, m.room.status = after, i18n.T("tui.room_insert_marked")
				}
				return nil, true
			}
			if m.room.cancel == nil && m.room.connected && !m.room.busy {
				m.askServerUsername()
			}
			return nil, true
		case "c":
			if m.room.cancel == nil && m.room.connected && !m.room.busy {
				if m.room.username == "" {
					m.askServerUsername()
					return nil, true
				}
				m.prompt, m.input = i18n.T("tui.room_name_prompt"), ""
				m.promptAction = func(name string) tea.Cmd {
					if name != "" {
						return m.askNewRoomPassword(name, m.room.username)
					}
					return nil
				}
			}
			return nil, true
		case "u":
			if m.room.cancel != nil && len(m.room.state.Members) > 0 {
				m.room.showMembers = !m.room.showMembers
				m.room.status, m.cursor = "", 0
			}
			return nil, true
		case "x":
			if m.room.showMembers {
				return m.askKickRoomMember(), true
			}
			if m.room.cancel != nil {
				if !m.canControlRoom() {
					m.room.status = i18n.T("tui.room_owner_required")
				} else if m.cursor > 0 && m.cursor <= len(m.room.state.Queue) {
					entry := m.room.state.Queue[m.cursor-1]
					if entry.EntryID == "" {
						m.room.status = i18n.T("tui.room_upgrade")
					} else {
						title := terminalLine(roomTrackTitle(entry.Title, entry.Video))
						m.askEditRoomQueue(entry.EntryID, i18n.T("tui.room_remove_queue_prompt", title), i18n.T("tui.room_queue_removed"))
					}
				}
				return nil, true
			}
		case "z":
			if m.room.cancel != nil && !m.room.showMembers && len(m.room.state.Queue) > 0 {
				if m.canControlRoom() {
					m.askEditRoomQueue("", i18n.T("tui.room_clear_queue_prompt"), i18n.T("tui.room_queue_cleared"))
				} else {
					m.room.status = i18n.T("tui.room_owner_required")
				}
			}
			return nil, true
		case "r":
			if m.room.cancel == nil {
				if m.room.server == "" {
					return m.loadRoomServers(), true
				}
				return m.loadRooms(), true
			}
			return nil, true
		case "l":
			if m.room.cancel != nil {
				m.leaveRoom()
				return m.loadRooms(), true
			}
			m.room = listeningRoom{id: m.room.id + 1}
			m.cursor = 0
			return m.loadRoomServers(), true
		case "o":
			if m.room.cancel == nil || m.room.showMembers || m.room.state.Source == "" || m.room.approvals == nil {
				return nil, true
			}
			source := m.room.state.Source
			m.prompt, m.input = i18n.T("tui.room_external_prompt")+terminalLine(source), ""
			m.promptAction = func(answer string) tea.Cmd {
				if strings.EqualFold(strings.TrimSpace(answer), "y") && m.room.state.Source == source && m.room.approvals != nil {
					select {
					case <-m.room.approvals:
					default:
					}
					m.room.approvals <- source
					m.room.status = i18n.T("tui.room_external_approved")
					id := m.room.id
					return func() tea.Msg {
						return roomExternalTrustResult{id: id, err: m.svc.TrustExternalMedia(m.ctx, source)}
					}
				}
				return nil
			}
			return nil, true
		case "e", "p":
			if !m.canQueueRoom() {
				return nil, true
			}
			isPlaylist := key == "p"
			label := i18n.T("tui.room_track_prompt")
			if isPlaylist {
				label = i18n.T("tui.room_playlist_prompt")
			}
			m.prompt, m.input = label, ""
			m.promptAction = func(input string) tea.Cmd { return m.queueRoom(input, isPlaylist, m.room.insertAfter) }
			return nil, true
		}
	}
	if m.room.cancel == nil {
		return nil, false
	}
	switch key {
	case "e", "E":
		if !m.canQueueRoom() {
			return nil, true
		}
		if m.tab == playlistTab {
			if m.accountPlaylistID != "" && key == "E" {
				tracks := m.tracks
				return m.submitRoomQueue(m.room.insertAfter, func(ctx context.Context, invite string, after *string) error {
					return m.svc.QueueRoomTracks(ctx, invite, tracks, after)
				}), true
			}
			if list, ok := m.accountSelection(); ok {
				return m.submitRoomQueue(m.room.insertAfter, func(ctx context.Context, invite string, after *string) error {
					tracks, err := m.svc.AccountPlaylistTracks(ctx, list.ID)
					if err != nil {
						return err
					}
					return m.svc.QueueRoomTracks(ctx, invite, tracks, after)
				}), true
			}
			name := m.playlist
			if m.accountPlaylistID != "" {
				name = ""
			}
			if name == "" && m.cursor < len(m.playlists) {
				name = m.playlists[m.cursor].Name
			}
			if name != "" && (key == "E" || m.playlist == "") {
				return m.submitRoomQueue(m.room.insertAfter, func(ctx context.Context, invite string, after *string) error {
					return m.svc.QueueLocalRoomPlaylist(ctx, invite, name, after)
				}), true
			}
		}
		if key == "e" {
			if track, ok := m.selection(); ok {
				return m.submitRoomQueue(m.room.insertAfter, func(ctx context.Context, invite string, after *string) error {
					return m.svc.QueueRoomTracks(ctx, invite, []youtube.Result{track}, after)
				}), true
			}
		}
		return nil, true
	case " ", "left", "right", "n", "s", "b":
		if !m.canControlRoom() {
			m.room.status = i18n.T("tui.room_owner_required")
			return nil, true
		}
		switch key {
		case " ":
			action := "pause"
			if m.room.state.Paused {
				action = "play"
			}
			return m.controlRoom(action, nil), true
		case "n", "s", "b":
			if m.room.state.QueueSupported {
				action := "next"
				if key == "b" {
					action = "previous"
				}
				if key == "s" {
					action = "shuffle"
				}
				return m.controlRoom(action, nil), true
			}
			m.room.status = i18n.T("tui.room_upgrade")
		default:
			step := 5.0
			if key == "left" {
				step = -5
			}
			target := math.Max(0, m.room.state.Position+step)
			return m.controlRoom("seek", &target), true
		}
		return nil, true
	case "+", "-":
		step := 5
		if key == "-" {
			step = -5
		}
		m.roomVolume(m.volume + step)
		return nil, true
	case "p", "r":
		return nil, true
	}
	return nil, false
}

func (m *dashboard) joinRoom(invite string) tea.Cmd {
	if invite == "" {
		return nil
	}
	return m.startRoom("", nil, func(context.Context, *app.RoomSession) (string, error) {
		return invite, nil
	})
}

func (m *dashboard) startRoom(name string, creation *roomCreation, admit func(context.Context, *app.RoomSession) (string, error)) tea.Cmd {
	if m.roomDone != nil {
		select {
		case <-m.roomDone:
		default:
			m.room.status = i18n.T("tui.room_session_closing")
			return nil
		}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	id := m.room.id + 1
	volume := make(chan int, 1)
	volume <- m.volume
	video := make(chan bool, 1)
	video <- m.showVideo
	approvals := make(chan string, 1)
	done := make(chan struct{})
	m.roomDone = done
	m.room.id, m.room.ctx, m.room.cancel = id, ctx, cancel
	m.room.invite, m.room.status, m.room.volume = "", i18n.T("tui.room_connecting"), volume
	m.room.connecting = true
	m.room.state = app.RoomState{}
	m.room.video, m.room.approvals = video, approvals
	m.cursor = 0
	send := m.send
	return func() tea.Msg {
		defer close(done)
		session, err := m.svc.OpenRoomSession(ctx)
		if err != nil {
			return roomEnded{id: id, err: err, creation: creation}
		}
		defer session.Close()
		invite, err := admit(ctx, session)
		if err != nil {
			return roomEnded{id: id, err: err, creation: creation}
		}
		send(roomAdmission{id: id, invite: invite, name: name})
		err = session.Follow(ctx, invite, func(text string) { send(roomFeedback{id, text}) },
			func(state app.RoomState) { send(roomUpdate{id, state}) }, volume, video, approvals)
		return roomEnded{id: id, err: err}
	}
}

func (m *dashboard) leaveRoom() {
	if m.room.cancel != nil {
		m.room.cancel()
		m.room = listeningRoom{
			id: m.room.id + 1, status: i18n.T("tui.room_left"), server: m.room.server, serverName: m.room.serverName,
			list: m.room.list, connected: m.room.connected, username: m.room.username,
			knownUsername: m.room.knownUsername,
		}
		m.cursor = 0
	}
}

func (m *dashboard) canQueueRoom() bool {
	switch {
	case m.room.cancel == nil:
		return false
	case !m.room.state.QueueSupported:
		m.room.status = i18n.T("tui.room_upgrade")
	case !m.room.state.Owner && !m.room.state.CanAppend:
		m.room.status = i18n.T("tui.room_add_restricted")
	default:
		return true
	}
	return false
}

func (m *dashboard) roomInsertionPoint() (*string, bool) {
	if !m.canQueueRoom() {
		return nil, false
	}
	if !m.room.state.InsertSupported {
		m.room.status = i18n.T("tui.room_upgrade")
		return nil, false
	}
	after := ""
	if m.cursor > 0 && m.cursor <= len(m.room.state.Queue) {
		after = m.room.state.Queue[m.cursor-1].EntryID
		if after == "" {
			m.room.status = i18n.T("tui.room_upgrade")
			return nil, false
		}
	}
	return &after, true
}

func (m *dashboard) queueRoom(input string, playlist bool, after *string) tea.Cmd {
	if input == "" {
		return nil
	}
	if isRoomPlaylist(input) {
		return m.queueRoomPlaylist(input, after)
	}
	return m.submitRoomQueue(after, func(ctx context.Context, invite string, after *string) error {
		return m.svc.QueueRoom(ctx, invite, input, playlist, after)
	})
}

func (m *dashboard) submitRoomQueue(after *string, submit func(context.Context, string, *string) error) tea.Cmd {
	state := m.room
	return func() tea.Msg {
		return roomQueueResult{state.id, after, submit(state.ctx, state.invite, after)}
	}
}

func (m *dashboard) controlRoom(action string, position *float64) tea.Cmd {
	state := m.room
	return func() tea.Msg {
		if err := m.svc.ControlRoom(state.ctx, state.invite, action, "", position); err != nil {
			return roomFeedback{state.id, err.Error()}
		}
		if action == "shuffle" {
			return roomFeedback{state.id, i18n.T("tui.room_shuffled")}
		}
		return nil
	}
}

func (m *dashboard) canControlRoom() bool {
	return m.room.state.Owner || m.room.state.CanControl
}

func roomTrackTitle(title, video string) string {
	if title == "" {
		return video
	}
	return title
}

func (m *dashboard) roomRows() []string {
	if m.room.server == "" && m.room.cancel == nil {
		rows := make([]string, 0, len(m.roomServers))
		for _, server := range m.roomServers {
			if server.Name == "" {
				rows = append(rows, server.URL)
			} else {
				rows = append(rows, server.Name+" · "+server.URL)
			}
		}
		return rows
	}
	if m.room.cancel == nil {
		rows := make([]string, 0, len(m.room.list))
		for _, entry := range m.room.list {
			lock := ""
			if entry.Locked {
				lock = "🔒 "
			}
			row := i18n.T("tui.room_members_count", lock, entry.Name, entry.Members)
			if entry.Everyone {
				row += i18n.T("tui.room_public_queue_label")
			}
			if entry.EveryoneControls {
				row += i18n.T("tui.room_public_control_label")
			}
			rows = append(rows, row)
		}
		return rows
	}
	if m.room.showMembers {
		rows := make([]string, 0, len(m.room.state.Members))
		for _, member := range m.room.state.Members {
			row := member.Username
			if member.Owner {
				row += " · " + i18n.T("tui.room_owner_role")
			}
			rows = append(rows, row)
		}
		return rows
	}
	if m.room.state.Video == "" {
		return nil
	}
	marker := "▶"
	if m.room.state.Paused {
		marker = "Ⅱ"
	}
	current := marker + "  " + roomTrackTitle(m.room.state.Title, m.room.state.Video)
	if m.room.insertAfter != nil && *m.room.insertAfter == "" {
		current += i18n.T("tui.room_insert_indicator")
	}
	rows := []string{current}
	for i, track := range m.room.state.Queue {
		row := fmt.Sprintf("%d  %s", i+1, roomTrackTitle(track.Title, track.Video))
		if m.room.insertAfter != nil && *m.room.insertAfter == track.EntryID {
			row += i18n.T("tui.room_insert_indicator")
		}
		rows = append(rows, row)
	}
	return rows
}

func (m *dashboard) roomExternalWaiting() bool {
	return m.room.status == i18n.T("app.room_external_waiting")
}

func (m *dashboard) roomShortcutLine() string {
	if m.room.cancel == nil {
		if m.room.server != "" {
			return muted.Render(i18n.T("tui.room_lobby_shortcuts"))
		}
		return muted.Render(i18n.T("tui.room_server_shortcuts"))
	}

	if m.room.showMembers {
		if m.room.state.Owner {
			return muted.Render(i18n.T("tui.room_manage_members"))
		}
		return muted.Render(i18n.T("tui.room_member_list_shortcuts"))
	}
	line := i18n.T("tui.room_guest_shortcuts")
	if m.room.state.Source != "" && m.roomExternalWaiting() {
		line = i18n.T("tui.room_external_approve_key") + " · " + line
	}
	if m.canControlRoom() {
		line += " · " + i18n.T("tui.room_playback_keys")
	}
	return muted.Render(line)
}

func (m *dashboard) roomQueueShortcutLine() string {
	if m.help || m.tab != roomTab || m.room.cancel == nil || m.room.showMembers {
		return ""
	}
	var actions []string
	if m.room.state.CanAppend || m.room.state.Owner {
		actions = append(actions, i18n.T("tui.room_add_keys"))
	}
	if m.canControlRoom() {
		actions = append(actions, i18n.T("tui.room_queue_edit_keys"))
	}
	return muted.Render(strings.Join(actions, " · "))
}

func (m *dashboard) loadRoomServers() tea.Cmd {
	id := m.room.id
	return func() tea.Msg {
		servers, err := m.svc.RoomServers()
		return roomServersResult{id: id, servers: servers, err: err}
	}
}

func (m *dashboard) connectRoomServer(profile app.RoomServer) tea.Cmd {
	m.room = listeningRoom{
		id: m.room.id + 1, server: profile.URL, serverName: profile.Name,
		knownUsername: profile.Username,
	}
	m.cursor = 0
	return m.loadRooms()
}

func (m *dashboard) askRoomServerAddress() {
	m.prompt, m.input = i18n.T("tui.room_server_prompt"), ""
	m.promptAction = func(address string) tea.Cmd {
		if address == "" {
			return nil
		}
		if strings.Contains(address, "#") {
			return m.joinRoom(address)
		}
		m.prompt, m.input = i18n.T("tui.room_server_name_prompt"), ""
		m.promptAction = func(name string) tea.Cmd {
			id := m.room.id
			return func() tea.Msg {
				profile := app.RoomServer{URL: address, Name: name}
				if err := m.svc.SaveRoomServer(m.ctx, profile); err != nil {
					return roomServersResult{id: id, err: err}
				}
				servers, err := m.svc.RoomServers()
				return roomServersResult{id: id, preferred: strings.TrimRight(strings.ToLower(address), "/"), servers: servers, err: err}
			}
		}
		return nil
	}
}

func (m *dashboard) askServerUsername() {
	m.prompt, m.input = i18n.T("tui.room_username_prompt"), m.room.knownUsername
	m.promptAction = func(username string) tea.Cmd {
		if username == "" {
			m.askServerUsername()
			return nil
		}
		m.room.username, m.room.knownUsername = username, username
		m.room.status = ""
		id, server, name := m.room.id, m.room.server, m.room.serverName
		return func() tea.Msg {
			err := m.svc.SaveRoomServer(m.ctx, app.RoomServer{URL: server, Name: name, Username: username})
			return roomUsernameSaved{id: id, err: err}
		}
	}
}

func (m *dashboard) loadRooms() tea.Cmd {
	server, id := m.room.server, m.room.id
	if server == "" || m.room.busy {
		return nil
	}
	m.room.busy, m.room.refreshed = true, time.Now()
	if m.room.list == nil {
		m.room.loadingList = true
		m.room.status = i18n.T("tui.room_loading")
	}
	return func() tea.Msg {
		list, err := m.svc.ListRooms(m.ctx, server)
		return roomDirectoryResult{id, list, err}
	}
}

func (m *dashboard) enterListedRoom(entry app.RoomListing, password string) tea.Cmd {
	server, username := m.room.server, m.room.username
	return m.startRoom(entry.Name, nil, func(ctx context.Context, session *app.RoomSession) (string, error) {
		return session.EnterRoom(ctx, server, entry.ID, username, password)
	})
}

func (m *dashboard) askNewRoomPassword(name, username string) tea.Cmd {
	m.prompt, m.input, m.promptSecret = i18n.T("tui.room_optional_password"), "", true
	m.promptAction = func(password string) tea.Cmd {
		m.askRoomPolicy(i18n.T("tui.room_policy_prompt"), func(everyone bool) tea.Cmd {
			m.askRoomPolicy(i18n.T("tui.room_control_policy_prompt"), func(everyoneControls bool) tea.Cmd {
				creation := roomCreation{name, username, password, everyone, everyoneControls}
				return m.createRoom(creation, "")
			})
			return nil
		})
		return nil
	}
	return nil
}

func (m *dashboard) createRoom(creation roomCreation, key string) tea.Cmd {
	server := m.room.server
	return m.startRoom(creation.name, &creation, func(ctx context.Context, session *app.RoomSession) (string, error) {
		return session.CreateRoom(ctx, server, creation.name, creation.username, creation.password, key, creation.everyone, creation.everyoneControls)
	})
}

func (m *dashboard) askRoomPolicy(label string, accept func(bool) tea.Cmd) {
	m.prompt, m.input = label, ""
	m.promptAction = func(policy string) tea.Cmd {
		policy = strings.TrimSpace(policy)
		if policy != "" && policy != "1" && policy != "2" {
			m.room.status = i18n.T("tui.room_bad_policy")
			m.askRoomPolicy(label, accept)
			return nil
		}
		return accept(policy == "2")
	}
}

func (m *dashboard) roomVolume(volume int) {
	m.volume = min(100, max(0, volume))
	if m.room.volume == nil {
		return
	}
	select {
	case <-m.room.volume:
	default:
	}
	m.room.volume <- m.volume
}

func (m *dashboard) roomMediaState() app.MediaState {
	state := m.room.state
	info := m.room.details
	playback := "Stopped"
	if state.Video != "" && !state.Stopped {
		playback = "Playing"
		if state.Paused {
			playback = "Paused"
		}
	}
	canControl := m.canControlRoom()
	title := state.Title
	if title == "" {
		title = roomTrackTitle(info.Title, state.Video)
	}
	artist, album := state.Artist, state.Album
	if artist == "" {
		artist = info.Artist
	}
	if album == "" {
		album = info.Album
	}
	return app.MediaState{
		ID: state.Video, Title: title, Artist: artist, Album: album, Artwork: info.Thumbnail,
		Status: playback, Position: state.Position, Duration: state.Duration, Volume: m.volume,
		CanPlay: canControl && state.Video != "", CanSeek: canControl && state.Video != "",
		CanNext: canControl && len(state.Queue) > 0, CanPrevious: canControl && state.HasPrevious,
	}
}

func (m *dashboard) roomMediaAction(action app.MediaAction) tea.Cmd {
	if action.Name == "volume" {
		m.roomVolume(int(action.Value*100 + 0.5))
		return nil
	}
	if !m.canControlRoom() {
		return nil
	}
	switch action.Name {
	case "play", "pause", "stop", "next", "previous":
		return m.controlRoom(action.Name, nil)
	case "toggle":
		next := "pause"
		if m.room.state.Paused {
			next = "play"
		}
		return m.controlRoom(next, nil)
	case "seek":
		target := math.Max(0, m.room.state.Position+action.Value)
		return m.controlRoom("seek", &target)
	}
	return nil
}

func (m *dashboard) askKickRoomMember() tea.Cmd {
	if !m.room.state.Owner || m.cursor >= len(m.room.state.Members) {
		return nil
	}
	target := m.room.state.Members[m.cursor]
	if target.Owner {
		m.room.status = i18n.T("tui.room_cannot_kick_owner")
		return nil
	}
	state := m.room
	m.prompt, m.input = i18n.T("tui.room_kick_prompt", terminalLine(target.Username)), ""
	m.promptAction = func(answer string) tea.Cmd {
		if !strings.EqualFold(answer, "y") {
			return nil
		}
		return func() tea.Msg {
			if err := m.svc.KickRoomMember(state.ctx, state.invite, target.ID); err != nil {
				return roomFeedback{state.id, err.Error()}
			}
			return roomFeedback{state.id, i18n.T("tui.room_kicked")}
		}
	}
	return nil
}

func (m *dashboard) askEditRoomQueue(entryID, prompt, success string) {
	state := m.room
	m.prompt, m.input = prompt, ""
	m.promptAction = func(answer string) tea.Cmd {
		if !strings.EqualFold(answer, "y") {
			return nil
		}
		return func() tea.Msg {
			if err := m.svc.EditRoomQueue(state.ctx, state.invite, entryID); err != nil {
				return roomFeedback{state.id, err.Error()}
			}
			return roomFeedback{state.id, success}
		}
	}
}
