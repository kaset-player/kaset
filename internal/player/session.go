package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// ErrMediaUnavailable marks a file that mpv could not load or play.
var ErrMediaUnavailable = errors.New("parça açılmadı")

type message struct {
	ID        uint64          `json:"request_id"`
	Data      json.RawMessage `json:"data"`
	Error     string          `json:"error"`
	Event     string          `json:"event"`
	Reason    string          `json:"reason"`
	FileError string          `json:"file_error"`
	Args      []string        `json:"args"`
}

type ipcConn interface {
	io.ReadWriteCloser
	SetWriteDeadline(time.Time) error
}

// Session owns an mpv process and its IPC connection.
type Session struct {
	closeOnce    sync.Once
	socket       ipcConn
	cancel       context.CancelFunc
	process      <-chan struct{}
	done         chan struct{}
	readErr      error
	pendingMu    sync.Mutex
	pendingID    uint64
	reply        chan message
	finished     chan message
	roomControls chan string
	seeks        chan struct{}
	command      chan struct{}
	nextID       uint64
}

// Start launches mpv and connects to its Unix socket.
func Start(ctx context.Context, path string, extraArgs ...string) (*Session, error) {
	return start(ctx, path, "--no-video", extraArgs)
}

// StartVideo launches mpv with its video window enabled.
func StartVideo(ctx context.Context, path string, extraArgs ...string) (*Session, error) {
	return start(ctx, path, "--vid=auto", extraArgs)
}

func start(ctx context.Context, path, videoOption string, extraArgs []string) (*Session, error) {
	processCtx, cancel := context.WithCancel(ctx)
	address := ipcAddress(path)
	required := []string{"--no-config", "--idle=yes", videoOption, "--no-terminal", "--input-ipc-server=" + address}
	cmd := exec.CommandContext(processCtx, mpvProgram, append(append([]string{}, extraArgs...), required...)...)
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("mpv başlatılamadı: %w", err)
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
			session := &Session{
				socket: socket, cancel: cancel, process: process,
				done:     make(chan struct{}),
				finished: make(chan message, 1), command: make(chan struct{}, 1),
				roomControls: make(chan string, 1), seeks: make(chan struct{}, 1),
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
				return nil, fmt.Errorf("mpv IPC açılmadan kapandı: %w", processErr)
			}
			return nil, fmt.Errorf("mpv IPC açılmadan kapandı")
		case <-startup.Done():
			cancel()
			<-process
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if lastDialError != nil {
				return nil, fmt.Errorf("mpv IPC bağlantısı kurulamadı: %w", lastDialError)
			}
			return nil, fmt.Errorf("mpv IPC bağlantısı kurulamadı: %w", startup.Err())
		case <-ticker.C:
		}
	}
}

func (s *Session) read() {
	defer close(s.done)
	decoder := json.NewDecoder(s.socket)
	for {
		var msg message
		if err := decoder.Decode(&msg); err != nil {
			s.readErr = fmt.Errorf("mpv IPC bağlantısı: %w", err)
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
			s.handleRoomControl(msg.Args)
		case msg.Event == "seek":
			select {
			case s.seeks <- struct{}{}:
			default:
			}
		case msg.Event == "end-file":
			select {
			case s.finished <- msg:
			default:
			}
		}
	}
}

// Command sends one IPC command and matches the reply by request ID.
func (s *Session) Command(ctx context.Context, args ...any) (json.RawMessage, error) {
	select {
	case s.command <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, s.readErr
	}
	defer func() { <-s.command }()
	if len(args) == 0 {
		return nil, fmt.Errorf("mpv komutu boş olamaz")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.nextID++
	reply := make(chan message, 1)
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
		return nil, fmt.Errorf("mpv IPC komutu gönderilemedi: %w", err)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, s.readErr
	case msg := <-reply:
		if msg.Error != "success" {
			return nil, fmt.Errorf("mpv komutu %v: %s", args[0], msg.Error)
		}
		return msg.Data, nil
	}
}

// Wait waits for the next end-of-file event in the session.
func (s *Session) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return s.readErr
	case end := <-s.finished:
		if end.Reason == "error" {
			return fmt.Errorf("%w: %s", ErrMediaUnavailable, end.FileError)
		}
		if end.Reason != "eof" {
			return fmt.Errorf("oynatma sona erdi (%s): %s", end.Reason, end.FileError)
		}
		return nil
	}
}

// Close stops mpv and reaps its process.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		_ = s.socket.Close()
		<-s.process
		<-s.done
	})
}

// Seeks reports seeks initiated in the active mpv session.
func (s *Session) Seeks() <-chan struct{} { return s.seeks }
