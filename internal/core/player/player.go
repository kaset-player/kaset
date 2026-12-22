// Package player controls mpv through JSON IPC.
package player

import (
	"context"
	"encoding/json"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// Conn sends a command and returns its response data.
type Conn interface {
	Command(context.Context, ...any) (json.RawMessage, error)
}

// Player provides playback commands over a connection.
type Player struct {
	conn Conn
}

// New creates a player using conn.
func New(conn Conn) *Player {
	return &Player{conn: conn}
}

// Load replaces the current playlist with source.
func (p *Player) Load(ctx context.Context, source string) error {
	_, err := p.conn.Command(ctx, "loadfile", source, "replace")
	return err
}

// SetPaused sets the pause state.
func (p *Player) SetPaused(ctx context.Context, paused bool) error {
	_, err := p.conn.Command(ctx, "set_property", "pause", paused)
	return err
}

// Position returns the current playback position in seconds.
func (p *Player) Position(ctx context.Context) (float64, error) {
	return p.secondsProperty(ctx, "time-pos")
}

// Duration reads the loaded track length in seconds.
func (p *Player) Duration(ctx context.Context) (float64, error) {
	return p.secondsProperty(ctx, "duration")
}

func (p *Player) secondsProperty(ctx context.Context, name string) (float64, error) {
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

// Seek moves the playback position by seconds.
func (p *Player) Seek(ctx context.Context, seconds int) error {
	_, err := p.conn.Command(ctx, "seek", seconds, "relative")
	return err
}

// Volume sets the playback volume.
func (p *Player) Volume(ctx context.Context, volume int) error {
	_, err := p.conn.Command(ctx, "set_property", "volume", volume)
	return err
}

// SeekTo moves playback to an absolute position in seconds.
func (p *Player) SeekTo(ctx context.Context, seconds float64) error {
	_, err := p.conn.Command(ctx, "seek", seconds, "absolute+exact")
	return err
}

// ShowText displays literal text on the video output for duration.
func (p *Player) ShowText(ctx context.Context, text string, duration time.Duration) error {
	_, err := p.conn.Command(ctx, "raw", "show-text", text, int(duration.Milliseconds()))
	return err
}

// IsPaused reports mpv's current pause property.
func (p *Player) IsPaused(ctx context.Context) (bool, error) {
	return p.boolProperty(ctx, "pause")
}

// IsSeeking reports whether mpv is still processing a seek.
func (p *Player) IsSeeking(ctx context.Context) (bool, error) {
	return p.boolProperty(ctx, "seeking")
}

// IsSeekable reports whether the currently loaded stream supports seeking.
func (p *Player) IsSeekable(ctx context.Context) (bool, error) {
	return p.boolProperty(ctx, "seekable")
}

func (p *Player) boolProperty(ctx context.Context, name string) (bool, error) {
	data, err := p.conn.Command(ctx, "get_property", name)
	if err != nil {
		return false, err
	}
	var value bool
	err = json.Unmarshal(data, &value)
	return value, err
}
