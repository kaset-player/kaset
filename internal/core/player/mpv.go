package player

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const roomControlMessage = "kaset-room-control"

type mpvConn interface {
	Command(context.Context, ...any) (json.RawMessage, error)
}

type ipcConn interface {
	io.ReadWriteCloser
	SetWriteDeadline(time.Time) error
}

type mpvMessage struct {
	ID        uint64          `json:"request_id"`
	Data      json.RawMessage `json:"data"`
	Error     string          `json:"error"`
	Event     string          `json:"event"`
	Reason    string          `json:"reason"`
	FileError string          `json:"file_error"`
	Args      []string        `json:"args"`
}

// MPVPlayer implements Player by driving an external mpv process over JSON IPC.
type MPVPlayer struct {
	conn       mpvConn
	session    *mpvSession
	runtimeDir string
	ownDir     bool

	stateMu sync.RWMutex
	state   PlayerState
}

// StartMPV spawns an mpv subprocess configured according to opts and connects to its JSON IPC endpoint.
func StartMPV(ctx context.Context, opts Options) (Player, error) {
	dir := opts.RuntimeDir
	ownDir := opts.OwnRuntimeDir
	if dir == "" {
		created, err := os.MkdirTemp("", "kaset-mpv-")
		if err != nil {
			return nil, err
		}
		dir = created
		ownDir = true
	}
	args, err := mpvLaunchArgs(opts, dir)
	if err != nil {
		if ownDir {
			_ = os.RemoveAll(dir)
		}
		return nil, err
	}
	videoOption := "--no-video"
	if opts.Video {
		videoOption = "--vid=auto"
	}
	session, err := startMPVSession(ctx, filepath.Join(dir, "mpv.sock"), videoOption, args)
	if err != nil {
		if ownDir {
			_ = os.RemoveAll(dir)
		}
		return nil, err
	}
	return &MPVPlayer{
		conn:       session,
		session:    session,
		runtimeDir: dir,
		ownDir:     ownDir,
		state: PlayerState{
			Paused: opts.Paused || opts.SyncRoom,
			Volume: opts.Volume,
		},
	}, nil
}

func newMPVWithConn(conn mpvConn) *MPVPlayer {
	return &MPVPlayer{conn: conn}
}

func mpvLaunchArgs(opts Options, dir string) ([]string, error) {
	args := slices.Clone(opts.ExtraArgs)
	var filter string
	switch opts.Equalizer {
	case "bass":
		filter = "bass=f=100:g=5"
	case "vocal":
		filter = "equalizer=f=2300:t=q:w=1:g=4"
	case "treble":
		filter = "treble=f=3500:g=5"
	}
	if filter != "" {
		args = append(args, "--af-add=lavfi=["+filter+"]")
	}

	if opts.LocalOnly {
		args = append(args, "--no-config", "--ytdl=no", "--load-unsafe-playlists=no")
	} else {
		args = append(args, "--load-unsafe-playlists=no")
		if opts.External {
			// Try yt-dlp first and let mpv open the original HTTP URL for direct streams.
			args = append(args,
				"--ytdl=yes",
				"--script-opts-append=ytdl_hook-try_ytdl_first=yes",
				"--ytdl-raw-options=no-playlist=,ignore-config=",
			)
		}
		if opts.Video && !opts.External {
			// Prefer seekable HTTP tracks. Some videos only offer HLS.
			args = append([]string{"--ytdl-format=bv*[protocol=https]+ba[protocol=https]/b[protocol=https]/bv*+ba/b"}, args...)
		}
	}

	if opts.Paused || opts.SyncRoom {
		args = append(args, "--pause")
	}
	if opts.SyncRoom {
		args = append(args, "--keep-open=yes")
		if opts.Video && !opts.LocalOnly {
			controlArgs, err := writeRoomControlArgs(dir)
			if err != nil {
				return nil, i18n.Errorf("app.mpv_room_shortcuts", err)
			}
			args = append(args, controlArgs...)
		}
	}
	if opts.Position > 0 {
		args = append(args, "--start="+strconv.FormatFloat(opts.Position, 'f', 3, 64))
	}
	return args, nil
}

func writeRoomControlArgs(dir string) ([]string, error) {
	path := filepath.Join(dir, "room-input.conf")
	const bindings = "SPACE script-message kaset-room-control toggle\n" +
		"p script-message kaset-room-control toggle\n" +
		"PLAYPAUSE script-message kaset-room-control toggle\n" +
		"> script-message kaset-room-control next\n" +
		"< script-message kaset-room-control previous\n" +
		"NEXT script-message kaset-room-control next\n" +
		"PREV script-message kaset-room-control previous\n"
	if err := os.WriteFile(path, []byte(bindings), 0o600); err != nil {
		return nil, err
	}
	return []string{
		"--input-conf=" + path,
		"--script-opts-append=osc-layout=bottombar",
		"--script-opts-append=osc-play_pause_mbtn_left_command=script-message kaset-room-control toggle",
		"--script-opts-append=osc-custom_button_1_content=<<",
		"--script-opts-append=osc-custom_button_1_mbtn_left_command=script-message kaset-room-control previous",
		"--script-opts-append=osc-custom_button_2_content=>>",
		"--script-opts-append=osc-custom_button_2_mbtn_left_command=script-message kaset-room-control next",
	}, nil
}

// Load replaces the current media item in mpv with source.
func (p *MPVPlayer) Load(ctx context.Context, source string) error {
	if _, err := p.conn.Command(ctx, "loadfile", source, "replace"); err != nil {
		return err
	}
	p.stateMu.Lock()
	p.state.Source = source
	p.state.Loaded = false
	p.stateMu.Unlock()
	return nil
}

// Play unpauses playback.
func (p *MPVPlayer) Play(ctx context.Context) error {
	return p.SetPaused(ctx, false)
}

// Pause pauses playback.
func (p *MPVPlayer) Pause(ctx context.Context) error {
	return p.SetPaused(ctx, true)
}

// SetPaused sets the pause property in mpv.
func (p *MPVPlayer) SetPaused(ctx context.Context, paused bool) error {
	if _, err := p.conn.Command(ctx, "set_property", "pause", paused); err != nil {
		return err
	}
	p.stateMu.Lock()
	p.state.Paused = paused
	p.stateMu.Unlock()
	return nil
}

// Seek shifts playback position relative to the current position.
func (p *MPVPlayer) Seek(ctx context.Context, deltaSeconds float64) error {
	_, err := p.conn.Command(ctx, "seek", deltaSeconds, "relative")
	return err
}

// SeekTo jumps to an exact absolute position in seconds.
func (p *MPVPlayer) SeekTo(ctx context.Context, positionSeconds float64) error {
	if _, err := p.conn.Command(ctx, "seek", positionSeconds, "absolute+exact"); err != nil {
		return err
	}
	p.stateMu.Lock()
	p.state.Position = positionSeconds
	p.stateMu.Unlock()
	return nil
}

// SetVolume sets the playback volume percentage.
func (p *MPVPlayer) SetVolume(ctx context.Context, volume int) error {
	if _, err := p.conn.Command(ctx, "set_property", "volume", volume); err != nil {
		return err
	}
	p.stateMu.Lock()
	p.state.Volume = volume
	p.stateMu.Unlock()
	return nil
}

// Stop halts active playback without tearing down the player process.
func (p *MPVPlayer) Stop(ctx context.Context) error {
	if _, err := p.conn.Command(ctx, "stop"); err != nil {
		return err
	}
	p.stateMu.Lock()
	p.state.Loaded = false
	p.stateMu.Unlock()
	return nil
}

// ShowText displays literal OSD text on the video window when present.
func (p *MPVPlayer) ShowText(ctx context.Context, text string, duration time.Duration) error {
	_, err := p.conn.Command(ctx, "raw", "show-text", text, int(duration.Milliseconds()))
	return err
}

// RefreshState queries mpv properties and updates the cached PlayerState snapshot.
func (p *MPVPlayer) RefreshState(ctx context.Context) (PlayerState, error) {
	pos, err := p.secondsProperty(ctx, "time-pos")
	if err != nil {
		p.stateMu.Lock()
		p.state.Loaded = false
		snapshot := p.state
		p.stateMu.Unlock()
		return snapshot, err
	}
	paused, pErr := p.boolProperty(ctx, "pause")
	seeking, _ := p.boolProperty(ctx, "seeking")
	seekable, _ := p.boolProperty(ctx, "seekable")
	dur, _ := p.secondsProperty(ctx, "duration")

	p.stateMu.Lock()
	p.state.Loaded = true
	p.state.Position = pos
	if pErr == nil {
		p.state.Paused = paused
	}
	p.state.Seeking = seeking
	p.state.Seekable = seekable
	if dur > 0 {
		p.state.Duration = dur
	}
	snapshot := p.state
	p.stateMu.Unlock()
	return snapshot, nil
}

// State returns the most recently cached PlayerState snapshot.
func (p *MPVPlayer) State() PlayerState {
	p.stateMu.RLock()
	defer p.stateMu.RUnlock()
	return p.state
}

// Events returns the asynchronous stream of player events.
func (p *MPVPlayer) Events() <-chan PlayerEvent {
	if p.session == nil {
		return nil
	}
	return p.session.events
}

// Close terminates the mpv subprocess and removes any owned runtime directory.
func (p *MPVPlayer) Close() error {
	if p.session != nil {
		p.session.Close()
	}
	if p.ownDir && p.runtimeDir != "" {
		_ = os.RemoveAll(p.runtimeDir)
	}
	return nil
}

func (p *MPVPlayer) secondsProperty(ctx context.Context, name string) (float64, error) {
	data, err := p.conn.Command(ctx, "get_property", name)
	if err != nil {
		return 0, err
	}
	var seconds float64
	if err := json.Unmarshal(data, &seconds); err != nil {
		return 0, i18n.Errorf("player.position_read", err)
	}
	return seconds, nil
}

func (p *MPVPlayer) boolProperty(ctx context.Context, name string) (bool, error) {
	data, err := p.conn.Command(ctx, "get_property", name)
	if err != nil {
		return false, err
	}
	var value bool
	err = json.Unmarshal(data, &value)
	return value, err
}

type mpvSession struct {
	closeOnce sync.Once
	socket    ipcConn
	cancel    context.CancelFunc
	process   <-chan struct{}
	done      chan struct{}
	readErr   error
	pendingMu sync.Mutex
	pendingID uint64
	reply     chan mpvMessage
	events    chan PlayerEvent
	command   chan struct{}
	nextID    uint64
}

func startMPVSession(ctx context.Context, path, videoOption string, extraArgs []string) (*mpvSession, error) {
	processCtx, cancel := context.WithCancel(ctx)
	address := ipcAddress(path)
	required := []string{"--no-config", "--idle=yes", videoOption, "--no-terminal", "--input-ipc-server=" + address}
	cmd := exec.CommandContext(processCtx, mpvProgram, append(append([]string{}, extraArgs...), required...)...)
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, i18n.Errorf("player.mpv_start", err)
	}

	process := make(chan struct{})
	var processErr error
	go func() {
		processErr = cmd.Wait()
		close(process)
	}()
	startup, stop := context.WithTimeout(ctx, ipcStartupTimeout)
	defer stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	var lastDialError error
	for {
		socket, err := dialIPC(startup, address, cmd.Process.Pid)
		if err == nil {
			session := &mpvSession{
				socket:  socket,
				cancel:  cancel,
				process: process,
				done:    make(chan struct{}),
				events:  make(chan PlayerEvent, 32),
				command: make(chan struct{}, 1),
			}
			go session.read()
			return session, nil
		}
		if startup.Err() == nil {
			lastDialError = err
		}
		select {
		case <-process:
			cancel()
			if processErr != nil {
				return nil, i18n.Errorf("player.mpv_exited_err", processErr)
			}
			return nil, i18n.Err("player.mpv_exited")
		case <-startup.Done():
			cancel()
			<-process
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if lastDialError != nil {
				return nil, i18n.Errorf("player.mpv_ipc_connect_err", lastDialError)
			}
			return nil, i18n.Errorf("player.mpv_ipc_connect", startup.Err())
		case <-ticker.C:
		}
	}
}

func (s *mpvSession) emitEvent(ev PlayerEvent) {
	select {
	case s.events <- ev:
	default:
	}
}

func (s *mpvSession) read() {
	defer func() {
		close(s.events)
		close(s.done)
	}()
	decoder := json.NewDecoder(s.socket)
	for {
		var msg mpvMessage
		if err := decoder.Decode(&msg); err != nil {
			s.readErr = i18n.Errorf("player.mpv_ipc_conn", err)
			return
		}
		switch {
		case msg.ID != 0:
			s.pendingMu.Lock()
			if msg.ID == s.pendingID {
				s.reply <- msg
				s.pendingID = 0
			}
			s.pendingMu.Unlock()
		case msg.Event == "client-message":
			if len(msg.Args) == 2 && msg.Args[0] == roomControlMessage {
				switch msg.Args[1] {
				case "toggle", "next", "previous":
					s.emitEvent(PlayerEvent{Kind: EventControl, Control: msg.Args[1]})
				}
			}
		case msg.Event == "seek":
			s.emitEvent(PlayerEvent{Kind: EventSeek})
		case msg.Event == "end-file":
			var endErr error
			switch msg.Reason {
			case "eof":
			case "error":
				endErr = fmt.Errorf("%w: %s", ErrMediaUnavailable, msg.FileError)
			default:
				endErr = fmt.Errorf("playback ended (%s): %s", msg.Reason, msg.FileError)
			}
			s.emitEvent(PlayerEvent{Kind: EventEnded, Err: endErr})
		}
	}
}

func (s *mpvSession) Command(ctx context.Context, args ...any) (json.RawMessage, error) {
	select {
	case s.command <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, s.readErr
	}
	defer func() { <-s.command }()
	if len(args) == 0 {
		return nil, i18n.Err("player.mpv_cmd_empty")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.nextID++
	reply := make(chan mpvMessage, 1)
	s.pendingMu.Lock()
	s.pendingID = s.nextID
	s.reply = reply
	s.pendingMu.Unlock()
	defer func() {
		s.pendingMu.Lock()
		s.pendingID = 0
		s.reply = nil
		s.pendingMu.Unlock()
	}()
	request := struct {
		Args []any  `json:"command"`
		ID   uint64 `json:"request_id"`
	}{Args: args, ID: s.nextID}

	writeCompleted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = s.socket.SetWriteDeadline(time.Now())
		close(writeCompleted)
	})
	err := json.NewEncoder(s.socket).Encode(request)
	if !stop() {
		<-writeCompleted
		_ = s.socket.SetWriteDeadline(time.Time{})
	}
	if err != nil {
		_ = s.socket.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, i18n.Errorf("player.mpv_cmd_send", err)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, s.readErr
	case msg := <-reply:
		if msg.Error != "success" {
			return nil, fmt.Errorf("mpv command %v: %s", args[0], msg.Error)
		}
		return msg.Data, nil
	}
}

func (s *mpvSession) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		_ = s.socket.Close()
		<-s.process
		<-s.done
	})
}
