// Package player defines the backend-agnostic playback contract and its implementations.
package player

import (
	"context"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrMediaUnavailable marks a media source that the player backend could not load or decode.
var ErrMediaUnavailable = i18n.Err("player.media_unavailable")

// Options configures a newly launched player backend instance.
type Options struct {
	RuntimeDir    string
	OwnRuntimeDir bool
	Video         bool
	Paused        bool
	Position      float64
	Volume        int
	SyncRoom      bool
	LocalOnly     bool
	External      bool
	Equalizer     string
	ExtraArgs     []string
}

// PlayerState represents a snapshot of playback properties.
type PlayerState struct {
	Source   string
	Loaded   bool
	Paused   bool
	Seeking  bool
	Seekable bool
	Position float64
	Duration float64
	Volume   int
}

// EventKind classifies an asynchronous event emitted by a Player.
type EventKind string

const (
	// EventEnded signals that the active media item finished (Err == nil on EOF).
	EventEnded EventKind = "ended"
	// EventSeek signals that a seek occurred in the player backend.
	EventSeek EventKind = "seek"
	// EventControl signals a user control action from a video window ("toggle", "next", "previous").
	EventControl EventKind = "control"
)

// PlayerEvent describes one asynchronous notification from a Player backend.
type PlayerEvent struct {
	Kind    EventKind
	Control string
	Err     error
}

// Player is the backend-agnostic media playback interface consumed by core use cases.
type Player interface {
	Load(ctx context.Context, source string) error
	Play(ctx context.Context) error
	Pause(ctx context.Context) error
	SetPaused(ctx context.Context, paused bool) error
	Seek(ctx context.Context, deltaSeconds float64) error
	SeekTo(ctx context.Context, positionSeconds float64) error
	SetVolume(ctx context.Context, volume int) error
	Stop(ctx context.Context) error
	ShowText(ctx context.Context, text string, duration time.Duration) error
	RefreshState(ctx context.Context) (PlayerState, error)
	State() PlayerState
	Events() <-chan PlayerEvent
	Close() error
}

// Starter launches and initializes a Player backend for the given options.
type Starter func(ctx context.Context, opts Options) (Player, error)
