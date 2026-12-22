package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

const (
	searchTab = iota
	libraryTab
	playlistTab
	queueTab
	downloadTab
	roomTab
	settingsTab
)

type dashboard struct {
	roomDone                    <-chan struct{}
	ctx                         context.Context
	svc                         *app.Service
	tab, cursor, width, height  int
	query, status, playlist     string
	prompt, input               string
	promptAction                func(string) tea.Cmd
	promptSecret                bool
	room                        listeningRoom
	roomServers                 []app.RoomServer
	edit, help                  bool
	helpOffset                  int
	results, library, tracks    []youtube.Result
	playlists                   []library.Playlist
	accountLists                []youtube.AccountPlaylist
	accountPlaylistID           string
	accountStatus               string
	accountEnabled, accountBusy bool
	queue                       app.PlaybackQueue
	current                     youtube.Result
	playing                     *app.Playback
	playCancel                  context.CancelFunc
	handoffCancel               context.CancelFunc
	playFailures                int
	showVideo                   bool
	playID, playSeq, handoffID  int
	volume                      int
	paused, shuffled            bool
	repeat                      int
	position                    float64
	cover                       string
	coverID                     string
	prefs                       app.Preferences
	jobs                        []job
	send                        func(tea.Msg)
	media                       chan app.MediaState
	updateBanner                string
	updateCritical              bool
	theme                       Theme
	noColor                     bool
}

type rowsMsg struct {
	tab  int
	name string
	rows []youtube.Result
	list []library.Playlist
	err  error
}
type mediaTrackDetails struct {
	track  youtube.Result
	roomID int
	playID int
}

type readyMsg struct {
	id int
	p  *app.Playback
}
type handoffReadyMsg struct {
	handoffID int
	oldPlayID int
	newPlayID int
	p         *app.Playback
	cancel    context.CancelFunc
}
type handoffFailedMsg struct {
	handoffID int
	err       error
}
type endedMsg struct {
	id  int
	err error
}
type playPosition struct {
	id       int
	position float64
}
type (
	dashboardCover  struct{ id, text string }
	playlistChanged struct{ err error }
	operationErr    struct{ err error }
	localScanMsg    struct {
		summary app.LocalScanSummary
		err     error
	}
	dashboardTick   struct{}
	updateNoticeMsg struct {
		notice app.UpdateNotice
		ok     bool
	}
	jobStatus int
	job       struct {
		id, title string
		status    jobStatus
		detail    string
	}
)

const (
	jobQueued jobStatus = iota
	jobRunning
	jobDone
	jobFailed
)

func (j job) label() string {
	switch j.status {
	case jobRunning:
		if j.detail != "" {
			return i18n.T("tui.job_downloading_progress", j.detail)
		}
		return i18n.T("tui.job_downloading")
	case jobDone:
		return i18n.T("tui.job_done")
	case jobFailed:
		return i18n.T("tui.job_failed", j.detail)
	default:
		return i18n.T("tui.job_queued")
	}
}

type jobMsg struct {
	id     string
	status jobStatus
	detail string
	done   bool
}

// Run opens the main terminal interface.
func Run(ctx context.Context, service *app.Service) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	prefs, err := service.Preferences()
	if err != nil {
		return err
	}
	var program *tea.Program
	model := &dashboard{
		ctx: ctx, svc: service, prefs: prefs, volume: prefs.Volume,
		theme: ResolveTheme(prefs.Theme, false),
		send:  func(msg tea.Msg) { program.Send(msg) }, media: make(chan app.MediaState, 1),
	}
	program = tea.NewProgram(model, tea.WithContext(ctx), tea.WithAltScreen(), tea.WithMouseCellMotion())
	go func() {
		_ = app.RunMedia(ctx, model.media, func(action app.MediaAction) { program.Send(action) })
	}()
	_, err = program.Run()
	cancel()
	if model.roomDone != nil {
		select {
		case <-model.roomDone:
		case <-time.After(4 * time.Second):
		}
	}
	return err
}

func (m *dashboard) Init() tea.Cmd {
	if m.svc == nil {
		return dashboardTimer()
	}
	ctx, svc := m.ctx, m.svc
	return tea.Batch(dashboardTimer(), func() tea.Msg {
		notice, ok := svc.CheckUpdateNotice(ctx)
		return updateNoticeMsg{notice: notice, ok: ok}
	})
}

func dashboardTimer() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return dashboardTick{} })
}

func (m *dashboard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.publishMedia()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m, m.key(msg)
	case tea.MouseMsg:
		return m, m.handleMouse(msg)
	case updateNoticeMsg:
		if msg.ok {
			m.updateBanner = msg.notice.Text
			m.updateCritical = msg.notice.Critical
		}
	case roomServersResult:
		if msg.id == m.room.id && m.room.server == "" {
			if msg.err != nil {
				m.room.status = msg.err.Error()
			} else {
				m.room.status, m.roomServers = "", msg.servers
				if m.tab == roomTab {
					m.cursor = min(m.cursor, max(0, len(msg.servers)-1))
					for i, server := range msg.servers {
						if msg.preferred == server.URL {
							m.cursor = i
							break
						}
					}
				}
			}
		}
	case roomUsernameSaved:
		if msg.id == m.room.id && msg.err != nil {
			m.room.status = msg.err.Error()
		}
	case roomDirectoryResult:
		if msg.id == m.room.id {
			m.room.busy = false
			if msg.err != nil {
				m.room.status = msg.err.Error()
			} else {
				firstConnection := !m.room.connected
				m.room.list, m.room.connected = msg.list, true
				if m.room.loadingList {
					m.room.loadingList = false
					m.room.status = ""
				}
				if m.tab == roomTab {
					m.cursor = min(m.cursor, max(0, len(msg.list)-1))
					if firstConnection && m.room.username == "" && m.promptAction == nil {
						m.askServerUsername()
					}
				}
			}
		}
	case roomAdmission:
		if msg.id == m.room.id && m.room.cancel != nil {
			m.cancelHandoff()
			if m.playCancel != nil {
				m.playCancel()
			}
			m.playSeq++
			m.playID = m.playSeq
			m.playing, m.current, m.position = nil, youtube.Result{}, 0
			m.room.invite, m.room.name = msg.invite, msg.name
		}
	case roomUpdate:
		if msg.id == m.room.id && m.room.cancel != nil {
			changed := m.room.state.Video != msg.state.Video
			m.updateRoomChat(msg.state)
			m.room.state = msg.state
			if m.tab == roomTab {
				m.cursor = min(m.cursor, max(0, m.rowCount()-1))
			}
			if m.room.connecting || strings.HasPrefix(m.room.status, i18n.T("app.room_track_playing", "")) {
				m.room.connecting = false
				m.room.status = ""
			}
			if !m.room.peerWarned && m.svc != nil {
				m.room.peerWarned = true
				if warn := m.svc.PeerWarning(msg.state.ServerVersion); warn != "" && m.room.status == "" {
					m.room.status = warn
				}
			}
			if changed {
				m.room.details = youtube.Result{}
				if msg.state.Source == "" {
					return m, m.loadMediaDetails(m.room.ctx, msg.state.Video, msg.id, 0)
				}
			}
		}
	case roomChatResult:
		if msg.id == m.room.id && m.room.cancel != nil {
			m.room.chatStatus = ""
			if msg.err != nil {
				m.room.chatStatus = msg.err.Error()
			}
		}
	case roomPlaylistProgress:
		if m.room.playlistOperation == msg.operation && !m.room.playlistCanceling {
			m.room.playlistResolving = false
			m.room.playlistStatus = i18n.T("tui.room_playlist_submitting")
			if msg.authenticated {
				m.room.playlistStatus = i18n.T("tui.room_private_playlist_submitting")
			}
		}
	case roomPlaylistResult:
		if m.room.playlistOperation == msg.operation {
			m.room.playlistOperation, m.room.playlistStatus = nil, ""
			m.room.playlistResolving, m.room.playlistCanceling = false, false
			m.updateRoomQueue(msg.result)
			if msg.result.err == nil && msg.authenticated {
				m.room.status = i18n.T("tui.room_private_playlist_added")
				if m.tab != roomTab {
					m.status = m.room.status
				}
			}
		}
	case roomQueueResult:
		m.updateRoomQueue(msg)
	case roomExternalTrustResult:
		if msg.id == m.room.id && msg.err != nil {
			m.room.status = msg.err.Error()
		}
	case roomFeedback:
		if msg.id == m.room.id && m.room.cancel != nil {
			if !strings.HasPrefix(msg.text, i18n.T("app.room_track_playing", "")) {
				m.room.status = msg.text
			}
		}
	case roomEnded:
		if msg.id == m.room.id && m.room.cancel != nil {
			m.leaveRoom()
			if msg.err != nil {
				m.room.status = msg.err.Error()
				if msg.creation != nil && errors.Is(msg.err, app.ErrCreationKeyRequired) &&
					m.tab == roomTab && m.promptAction == nil {
					m.prompt, m.input, m.promptSecret = i18n.T("tui.room_creation_key_prompt"), "", true
					m.promptAction = func(key string) tea.Cmd {
						if key == "" {
							return nil
						}
						return m.createRoom(*msg.creation, key)
					}
				}
			}
		}
	case app.MediaAction:
		return m, m.mediaAction(msg)
	case accountCatalogMsg:
		m.accountEnabled, m.accountBusy, m.accountLists = msg.catalog.Enabled, false, msg.catalog.Lists
		m.accountStatus = ""
		if msg.err != nil {
			m.accountStatus = i18n.T("tui.account_playlist_unavailable")
		}
		if m.tab == playlistTab && m.playlist == "" {
			m.cursor = min(m.cursor, max(0, m.rowCount()-1))
		}
	case accountTracksMsg:
		if m.tab == playlistTab && msg.id == m.accountPlaylistID {
			m.status = ""
			if msg.err != nil {
				m.status = i18n.T("tui.account_playlist_unavailable")
			} else {
				m.tracks = msg.rows
				return m, m.preview()
			}
		}
	case rowsMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		switch msg.tab {
		case searchTab:
			m.results = msg.rows
		case libraryTab:
			m.library = msg.rows
		case playlistTab:
			if msg.name != "" {
				if msg.name != m.playlist || m.accountPlaylistID != "" {
					return m, nil
				}
				m.tracks = msg.rows
			} else {
				m.playlists = msg.list
			}
		}
		if msg.tab == m.tab {
			m.cursor, m.status = 0, ""
			return m, m.preview()
		}
	case mediaTrackDetails:
		if msg.roomID != 0 {
			if msg.roomID == m.room.id && msg.track.ID == m.room.state.Video {
				m.room.details = msg.track
			}
		} else if msg.playID == m.playID && msg.track.ID == m.current.ID {
			m.current.Album, m.current.Thumbnail = msg.track.Album, msg.track.Thumbnail
			if msg.track.Artist != "" {
				m.current.Artist = msg.track.Artist
			}
		}
	case readyMsg:
		if msg.id == m.playID {
			m.playing, m.status = msg.p, ""
			volume := m.volume
			return m, tea.Batch(
				m.control(func(ctx context.Context, p *app.Playback) error { return p.Volume(ctx, volume) }),
				m.loadMediaDetails(m.ctx, m.current.ID, 0, msg.id),
			)
		}
	case handoffReadyMsg:
		if msg.handoffID == m.handoffID && msg.oldPlayID == m.playID {
			oldCancel := m.playCancel
			m.playID = msg.newPlayID
			m.playCancel = msg.cancel
			m.playing = msg.p
			m.handoffCancel = nil
			m.status = ""
			if oldCancel != nil {
				oldCancel()
			}
			volume, paused := m.volume, m.paused
			return m, m.control(func(ctx context.Context, p *app.Playback) error {
				if err := p.Volume(ctx, volume); err != nil {
					return err
				}
				return p.Pause(ctx, paused)
			})
		}
		if msg.cancel != nil {
			msg.cancel()
		}
	case handoffFailedMsg:
		if msg.handoffID == m.handoffID {
			m.handoffCancel = nil
			m.status = i18n.T("tui.video_handoff_failed")
		}
	case endedMsg:
		if msg.id == m.playID {
			m.playing, m.current, m.position = nil, youtube.Result{}, 0
			if errors.Is(msg.err, player.ErrMediaUnavailable) {
				m.playFailures++
				items, _ := m.queue.Items()
				if m.playFailures < len(items) {
					if next, ok := m.queue.Move(1, false); ok {
						return m, m.startTrack(next)
					}
				}
			}
			if msg.err != nil {
				m.status = msg.err.Error()
			} else if next, ok := m.queue.Move(1, true); ok {
				return m, m.start(next)
			}
		}
	case dashboardTick:
		if m.tab == roomTab && m.room.cancel == nil && m.room.server != "" &&
			m.promptAction == nil && time.Since(m.room.refreshed) > 3*time.Second {
			return m, tea.Batch(dashboardTimer(), m.loadRooms())
		}
		if m.playing != nil {
			p, id, ctx := m.playing, m.playID, m.ctx
			return m, tea.Batch(dashboardTimer(), func() tea.Msg {
				ctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
				defer cancel()
				pos, err := p.Position(ctx)
				if err != nil {
					return nil
				}
				return playPosition{id, pos}
			})
		}
		return m, dashboardTimer()
	case playPosition:
		if msg.id == m.playID {
			m.position = msg.position
		}
	case dashboardCover:
		if msg.id == m.coverID {
			m.cover = msg.text
		}
	case jobMsg:
		for i, j := range m.jobs {
			if j.id == msg.id {
				m.jobs[i].status = msg.status
				m.jobs[i].detail = msg.detail
				break
			}
		}
		if msg.done {
			return m, m.startJobs()
		}
	case playlistChanged:
		if msg.err != nil {
			m.status = msg.err.Error()
		} else {
			m.status = i18n.T("tui.playlist_updated")
			return m, m.loadTab()
		}
	case localScanMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		} else {
			m.status = i18n.T("tui.local_scan_done",
				msg.summary.Added, msg.summary.Updated, msg.summary.Skipped, msg.summary.Missing)
			return m, m.loadTab()
		}
	case operationErr:
		if msg.err != nil {
			m.status = msg.err.Error()
		}
	}
	return m, nil
}

func (m *dashboard) key(key tea.KeyMsg) tea.Cmd {
	k := key.String()
	if k == "ctrl+c" || k == "q" && !m.edit && m.promptAction == nil {
		m.cancelHandoff()
		if m.playCancel != nil {
			m.playCancel()
		}
		m.leaveRoom()
		return tea.Quit
	}
	if m.promptAction != nil {
		switch key.Type {
		case tea.KeyEsc:
			m.promptAction = nil
			m.input, m.promptSecret = "", false
		case tea.KeyEnter:
			action := m.promptAction
			m.promptAction = nil
			input := strings.TrimSpace(m.input)
			m.input, m.promptSecret = "", false
			return action(input)
		case tea.KeyBackspace:
			runes := []rune(m.input)
			m.input = string(runes[:max(0, len(runes)-1)])
		case tea.KeyRunes:
			m.input += string(key.Runes)
		case tea.KeySpace:
			m.input += " "
		}
		return nil
	}
	if k == "esc" && m.room.playlistOperation != nil && m.room.playlistResolving {
		m.room.playlistOperation.cancel()
		m.room.playlistResolving = false
		m.room.playlistCanceling = true
		m.room.playlistStatus = i18n.T("tui.room_playlist_canceling")
		return nil
	}
	if m.edit {
		switch key.Type {
		case tea.KeyEsc:
			m.edit = false
		case tea.KeyEnter:
			query := strings.TrimSpace(m.query)
			m.edit = false
			if query != "" {
				m.status = i18n.T("tui.searching")
				return func() tea.Msg {
					rows, err := m.svc.Search(m.ctx, query, 0)
					return rowsMsg{tab: searchTab, rows: rows, err: err}
				}
			}
		case tea.KeyBackspace:
			runes := []rune(m.query)
			m.query = string(runes[:max(0, len(runes)-1)])
		case tea.KeySpace:
			m.query += " "
		case tea.KeyRunes:
			m.query += string(key.Runes)
		}
		return nil
	}
	if m.help {
		switch k {
		case "esc", "?":
			m.help = false
			if m.showChat() {
				m.room.chatRead = m.room.chatLatest
			}
		case "up", "k":
			m.helpOffset = max(0, m.helpOffset-1)
		case "down", "j":
			maxOffset := max(0, len(m.helpRows())-max(1, m.height-6))
			m.helpOffset = min(maxOffset, m.helpOffset+1)
		}
		return nil
	}
	if cmd, handled := m.settingsKey(k); handled {
		return cmd
	}
	if cmd, handled := m.accountPlaylistKey(k); handled {
		return cmd
	}
	if cmd, handled := m.roomKey(k); handled {
		return cmd
	}
	switch k {
	case "v":
		return m.toggleVideo()
	case "1", "2", "3", "4", "5", "6", "7":
		m.accountPlaylistID = ""
		m.tab, m.cursor, m.playlist = int(k[0]-'1'), 0, ""
		if m.showChat() {
			m.room.chatRead = m.room.chatLatest
		}
		return tea.Batch(m.loadTab(), m.preview())
	case "/":
		m.accountPlaylistID = ""
		m.tab, m.cursor, m.playlist, m.edit = searchTab, 0, "", true
		return m.preview()
	case "?":
		m.help, m.helpOffset = true, 0
	case "esc":
		if m.tab == playlistTab && m.playlist != "" {
			m.playlist, m.accountPlaylistID, m.cursor = "", "", 0
			return m.preview()
		}
		m.help = false
		if m.showChat() {
			m.room.chatRead = m.room.chatLatest
		}
	case "j", "down":
		m.cursor = min(m.cursor+1, max(0, m.rowCount()-1))
		return m.preview()
	case "k", "up":
		m.cursor = max(0, m.cursor-1)
		return m.preview()
	case "c":
		if m.tab == playlistTab && m.playlist == "" {
			m.prompt, m.input = i18n.T("tui.playlist_name_prompt"), ""
			m.promptAction = func(name string) tea.Cmd {
				if name == "" {
					return nil
				}
				return func() tea.Msg { return playlistChanged{m.svc.CreatePlaylist(m.ctx, name)} }
			}
		}
	case "F":
		if m.tab == libraryTab {
			m.prompt, m.input = i18n.T("tui.local_folder_prompt"), ""
			m.promptAction = func(dir string) tea.Cmd {
				if dir == "" {
					return nil
				}
				m.status = i18n.T("tui.local_scanning")
				return func() tea.Msg {
					if _, err := m.svc.AddLocalFolder(m.ctx, dir); err != nil {
						return localScanMsg{err: err}
					}
					summary, err := m.svc.ScanLocalFolders(m.ctx)
					return localScanMsg{summary: summary, err: err}
				}
			}
		}
	case "S":
		if m.tab == libraryTab {
			m.status = i18n.T("tui.local_scanning")
			return func() tea.Msg {
				summary, err := m.svc.ScanLocalFolders(m.ctx)
				return localScanMsg{summary: summary, err: err}
			}
		}
	case "enter":
		if m.tab == playlistTab && m.playlist == "" && m.cursor < len(m.playlists) {
			m.playlist, m.tracks, m.cursor = m.playlists[m.cursor].Name, nil, 0
			return m.loadTab()
		}
		if m.room.cancel != nil {
			m.status = i18n.T("tui.room_local_blocked")
			return nil
		}
		parts := m.visibleTracks()
		if m.cursor < len(parts) {
			m.queue.Replace(parts, m.cursor)
			track, _ := m.queue.Current()
			return m.start(track)
		}
	case "a":
		if track, ok := m.selection(); ok {
			m.prompt, m.input = i18n.T("tui.playlist_add_prompt"), ""
			m.promptAction = func(name string) tea.Cmd {
				if name == "" {
					return nil
				}
				return func() tea.Msg {
					return playlistChanged{m.svc.AddToPlaylist(m.ctx, name, track.ID)}
				}
			}
		}
	case "x":
		if track, ok := m.selection(); ok && m.tab == playlistTab && m.playlist != "" {
			name := m.playlist
			m.prompt, m.input = i18n.T("tui.playlist_remove_prompt"), ""
			m.promptAction = func(answer string) tea.Cmd {
				if !strings.EqualFold(answer, "y") {
					return nil
				}
				return func() tea.Msg {
					return playlistChanged{m.svc.RemoveFromPlaylist(m.ctx, name, track.ID)}
				}
			}
		}
	case "o":
		name := m.playlist
		if m.tab == playlistTab && name == "" && m.cursor < len(m.playlists) {
			name = m.playlists[m.cursor].Name
		}
		if name != "" {
			m.status = i18n.T("tui.offline_preparing")
			return func() tea.Msg {
				return playlistChanged{m.svc.SetPlaylistOffline(m.ctx, name, true)}
			}
		}
	case "d":
		tracks := m.visibleTracks()
		if m.cursor < len(tracks) {
			m.enqueueDownload(tracks[m.cursor])
			return m.startJobs()
		}
	case "n", "p":
		delta := 1
		if k == "p" {
			delta = -1
		}
		if track, ok := m.queue.Move(delta, false); ok {
			return m.start(track)
		}
	case "s":
		m.shuffled = m.queue.ToggleShuffle()
	case "r":
		m.repeat = int(m.queue.CycleRepeat())
	case " ":
		if m.playing != nil {
			m.paused = !m.paused
			paused := m.paused
			return m.control(func(ctx context.Context, p *app.Playback) error { return p.Pause(ctx, paused) })
		}
	case "left", "right":
		seconds := 5
		if k == "left" {
			seconds = -5
		}
		return m.control(func(ctx context.Context, p *app.Playback) error { return p.Seek(ctx, seconds) })
	case "+", "-":
		if k == "+" {
			m.volume = min(100, m.volume+5)
		} else {
			m.volume = max(0, m.volume-5)
		}
		volume := m.volume
		return m.control(func(ctx context.Context, p *app.Playback) error { return p.Volume(ctx, volume) })
	}
	return nil
}

func (m *dashboard) loadTab() tea.Cmd {
	name, tab := m.playlist, m.tab
	switch tab {
	case libraryTab:
		return func() tea.Msg {
			rows, err := m.svc.LibraryResults(m.ctx)
			return rowsMsg{tab: tab, rows: rows, err: err}
		}
	case roomTab:
		if m.room.server == "" && m.room.cancel == nil {
			return m.loadRoomServers()
		}
		if m.room.connected && m.room.username == "" && m.room.cancel == nil {
			m.askServerUsername()
		}
	case playlistTab:
		if name == "" {
			return tea.Batch(m.loadAccountCatalog(false), func() tea.Msg {
				list, err := m.svc.Playlists(m.ctx)
				return rowsMsg{tab: tab, list: list, err: err}
			})
		}
		if m.accountPlaylistID == "" {
			return func() tea.Msg {
				rows, err := m.svc.PlaylistResults(m.ctx, name)
				return rowsMsg{tab: tab, name: name, rows: rows, err: err}
			}
		}
	}
	return nil
}

func (m *dashboard) visibleTracks() []youtube.Result {
	switch m.tab {
	case searchTab:
		return m.results
	case libraryTab:
		return m.library
	case playlistTab:
		if m.playlist != "" {
			return m.tracks
		}
	case queueTab:
		items, _ := m.queue.Items()
		return items
	}
	return nil
}

func (m *dashboard) rowCount() int {
	if m.tab == playlistTab && m.playlist == "" {
		if m.accountEnabled {
			return len(m.playlists) + 1 + len(m.accountLists)
		}
		return len(m.playlists)
	}
	if m.tab == downloadTab {
		return len(m.jobs)
	}
	if m.tab == settingsTab {
		return len(m.settingsRows())
	}
	if m.tab == roomTab {
		if m.room.server == "" && m.room.cancel == nil {
			return len(m.roomServers)
		}
		if m.room.cancel == nil {
			return len(m.room.list)
		}
		if m.room.showMembers {
			return len(m.room.state.Members)
		}
		return len(m.room.state.Queue) + 1
	}
	return len(m.visibleTracks())
}

func (m *dashboard) selection() (youtube.Result, bool) {
	tracks := m.visibleTracks()
	if m.cursor < len(tracks) {
		return tracks[m.cursor], true
	}
	return youtube.Result{}, false
}

func (m *dashboard) preview() tea.Cmd {
	tracks := m.visibleTracks()
	if m.cursor >= len(tracks) || m.prefs.ThumbProtocol == "off" {
		m.cover, m.coverID = "", ""
		return nil
	}
	id := tracks[m.cursor].ID
	if id == m.coverID {
		return nil
	}
	m.cover, m.coverID = "", id
	return func() tea.Msg {
		img, err := m.svc.Thumbnail(m.ctx, id)
		if err != nil {
			return nil
		}
		text, err := renderThumbnail(img, "symbols", 16, 8, 8, 16)
		if err != nil {
			return nil
		}
		return dashboardCover{id, text}
	}
}

func (m *dashboard) start(track youtube.Result) tea.Cmd {
	m.playFailures = 0
	return m.startTrack(track)
}

func (m *dashboard) toggleVideo() tea.Cmd {
	m.showVideo = !m.showVideo
	label := i18n.T("tui.video_disabled")
	if m.showVideo {
		label = i18n.T("tui.video_enabled")
	}
	if m.room.video != nil {
		select {
		case <-m.room.video:
		default:
		}
		m.room.video <- m.showVideo
		m.room.status = label
		m.status = label
		return nil
	}
	if m.current.ID != "" {
		if m.playing != nil {
			return m.handoffVideo(m.current)
		}
		return m.startTrackAt(m.current, m.position, m.paused)
	}
	m.status = label
	return nil
}

func (m *dashboard) cancelHandoff() {
	m.handoffID++
	if m.handoffCancel != nil {
		m.handoffCancel()
		m.handoffCancel = nil
	}
}

func (m *dashboard) handoffVideo(track youtube.Result) tea.Cmd {
	m.cancelHandoff()
	ctx, cancel := context.WithCancel(m.ctx)
	m.handoffCancel = cancel
	m.playSeq++
	handoffID, oldPlayID, newPlayID := m.handoffID, m.playID, m.playSeq
	oldPlaying := m.playing
	targetVideo, startPos, volume, paused := m.showVideo, m.position, m.volume, m.paused
	if targetVideo {
		m.status = i18n.T("tui.video_preparing")
	} else {
		m.status = i18n.T("tui.audio_switching")
	}
	return func() tea.Msg {
		defer cancel()
		mode := app.PlaybackMode{Video: targetVideo, Position: startPos, Paused: true}
		p, err := m.svc.StartPlaybackAt(ctx, track.ID, volume, mode)
		if err != nil {
			return handoffFailedMsg{handoffID: handoffID, err: err}
		}
		defer p.Close()
		if err := p.WaitReady(ctx, targetVideo); err != nil {
			return handoffFailedMsg{handoffID: handoffID, err: err}
		}
		pos := startPos
		if oldPlaying != nil {
			posCtx, posCancel := context.WithTimeout(ctx, 300*time.Millisecond)
			if cur, err := oldPlaying.Position(posCtx); err == nil && cur >= 0 {
				pos = cur
			}
			posCancel()
		}
		_ = p.SeekTo(ctx, pos)
		_ = p.Volume(ctx, volume)
		if !paused {
			_ = p.Pause(ctx, false)
		}
		m.send(handoffReadyMsg{handoffID: handoffID, oldPlayID: oldPlayID, newPlayID: newPlayID, p: p, cancel: cancel})
		return endedMsg{newPlayID, p.Wait(ctx)}
	}
}

func (m *dashboard) startTrack(track youtube.Result) tea.Cmd {
	return m.startTrackAt(track, 0, false)
}

func (m *dashboard) startTrackAt(track youtube.Result, position float64, paused bool) tea.Cmd {
	m.cancelHandoff()
	if m.playCancel != nil {
		m.playCancel()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.playCancel = cancel
	m.playSeq++
	m.playID = m.playSeq
	id, volume := m.playID, m.volume
	mode := app.PlaybackMode{Video: m.showVideo, Position: position, Paused: paused}
	m.current, m.playing, m.status, m.paused, m.position = track, nil, i18n.T("tui.playback_starting"), paused, position
	return func() tea.Msg {
		defer cancel()
		p, err := m.svc.StartPlaybackAt(ctx, track.ID, volume, mode)
		if err != nil {
			return endedMsg{id, err}
		}
		defer p.Close()
		m.send(readyMsg{id, p})
		return endedMsg{id, p.Wait(ctx)}
	}
}

func (m *dashboard) control(fn func(context.Context, *app.Playback) error) tea.Cmd {
	p, ctx := m.playing, m.ctx
	if p == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return operationErr{fn(ctx, p)}
	}
}

func (m *dashboard) enqueueDownload(track youtube.Result) {
	for i, j := range m.jobs {
		if j.id == track.ID {
			if j.status == jobFailed {
				m.jobs[i].status, m.jobs[i].detail = jobQueued, ""
			}
			return
		}
	}
	m.jobs = append(m.jobs, job{id: track.ID, title: track.Title, status: jobQueued})
}

func (m *dashboard) startJobs() tea.Cmd {
	active := 0
	for _, j := range m.jobs {
		if j.status == jobRunning {
			active++
		}
	}
	var cmds []tea.Cmd
	for i, j := range m.jobs {
		if active >= m.prefs.MaxDownloads {
			break
		}
		if j.status != jobQueued {
			continue
		}
		active++
		m.jobs[i].status, m.jobs[i].detail = jobRunning, ""
		id := j.id
		cmds = append(cmds, func() tea.Msg {
			_, err := m.svc.DownloadProgress(m.ctx, id, "", func(progress string) {
				m.send(jobMsg{id: id, status: jobRunning, detail: progress})
			})
			if err != nil {
				return jobMsg{id: id, status: jobFailed, detail: err.Error(), done: true}
			}
			return jobMsg{id: id, status: jobDone, done: true}
		})
	}
	return tea.Batch(cmds...)
}

func (m *dashboard) publishMedia() {
	if m.media == nil {
		return
	}
	status := "Stopped"
	if m.playing != nil {
		status = "Playing"
		if m.paused {
			status = "Paused"
		}
	}
	items, cursor := m.queue.Items()
	hasQueue := len(items) > 0
	state := app.MediaState{
		ID: m.current.ID, Title: m.current.Title, Artist: m.current.Artist,
		Album: m.current.Album, Artwork: m.current.Thumbnail,
		Status: status, Position: m.position, Duration: m.current.Duration, Volume: m.volume,
		CanPlay: hasQueue, CanSeek: m.playing != nil,
		CanNext:     hasQueue && (m.repeat == 2 || cursor+1 < len(items)),
		CanPrevious: hasQueue && (m.repeat == 2 || cursor > 0),
	}
	if m.room.cancel != nil {
		state = m.roomMediaState()
	}
	select {
	case <-m.media:
	default:
	}
	m.media <- state
}

func (m *dashboard) mediaAction(action app.MediaAction) tea.Cmd {
	if m.room.cancel != nil {
		return m.roomMediaAction(action)
	}
	switch action.Name {
	case "next", "previous":
		step := 1
		if action.Name == "previous" {
			step = -1
		}
		if track, ok := m.queue.Move(step, false); ok {
			return m.start(track)
		}
	case "stop":
		m.cancelHandoff()
		if m.playCancel != nil {
			m.playCancel()
		}
		m.playSeq++
		m.playID = m.playSeq
		m.playing, m.current, m.position, m.paused = nil, youtube.Result{}, 0, false
	case "play", "pause", "toggle":
		if m.playing == nil {
			if action.Name != "pause" && m.current.ID == "" {
				if track, ok := m.queue.Current(); ok {
					return m.start(track)
				}
			}
			return nil
		}
		paused := action.Name == "pause" || action.Name == "toggle" && !m.paused
		m.paused = paused
		return m.control(func(ctx context.Context, p *app.Playback) error { return p.Pause(ctx, paused) })
	case "seek":
		return m.control(func(ctx context.Context, p *app.Playback) error { return p.Seek(ctx, int(action.Value)) })
	case "volume":
		volume := int(action.Value*100 + 0.5)
		m.volume = volume
		return m.control(func(ctx context.Context, p *app.Playback) error { return p.Volume(ctx, volume) })
	}
	return nil
}

func (m *dashboard) loadMediaDetails(ctx context.Context, id string, roomID, playID int) tea.Cmd {
	if id == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		details, err := m.svc.TrackDetails(ctx, id)
		if err != nil {
			return nil
		}
		return mediaTrackDetails{details, roomID, playID}
	}
}
