package player

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// OSDMessage records one ShowText call sent to FakePlayer.
type OSDMessage struct {
	Text     string
	Duration time.Duration
}

// FakePlayer is an in-memory Player implementation for deterministic unit tests.
type FakePlayer struct {
	mu         sync.Mutex
	state      PlayerState
	refreshErr error
	loadErr    error
	osd        []OSDMessage
	seeks      []float64
	closed     bool
	closeOnce  sync.Once
	events     chan PlayerEvent
}

// NewFake creates a ready-to-use FakePlayer with initial state derived from opts.
func NewFake(opts Options) *FakePlayer {
	return &FakePlayer{
		state: PlayerState{
			Loaded:   true,
			Paused:   opts.Paused || opts.SyncRoom,
			Seekable: true,
			Position: opts.Position,
			Duration: 180,
			Volume:   opts.Volume,
		},
		events: make(chan PlayerEvent, 32),
	}
}

// Load records source as loaded unless SetLoadError was configured.
func (f *FakePlayer) Load(_ context.Context, source string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loadErr != nil {
		return f.loadErr
	}
	f.state.Source = source
	f.state.Loaded = true
	return nil
}

// Play sets Paused to false.
func (f *FakePlayer) Play(ctx context.Context) error {
	return f.SetPaused(ctx, false)
}

// Pause sets Paused to true.
func (f *FakePlayer) Pause(ctx context.Context) error {
	return f.SetPaused(ctx, true)
}

// SetPaused sets the paused state.
func (f *FakePlayer) SetPaused(_ context.Context, paused bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Paused = paused
	return nil
}

// Seek adjusts Position by deltaSeconds.
func (f *FakePlayer) Seek(_ context.Context, deltaSeconds float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Position = max(0, f.state.Position+deltaSeconds)
	f.seeks = append(f.seeks, f.state.Position)
	return nil
}

// SeekTo sets Position to positionSeconds.
func (f *FakePlayer) SeekTo(_ context.Context, positionSeconds float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Position = positionSeconds
	f.seeks = append(f.seeks, positionSeconds)
	return nil
}

// SetVolume updates Volume.
func (f *FakePlayer) SetVolume(_ context.Context, volume int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Volume = volume
	return nil
}

// Stop marks media unloaded and paused.
func (f *FakePlayer) Stop(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.Loaded = false
	f.state.Paused = true
	return nil
}

// ShowText records an OSD notification.
func (f *FakePlayer) ShowText(_ context.Context, text string, duration time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.osd = append(f.osd, OSDMessage{Text: text, Duration: duration})
	return nil
}

// RefreshState returns the current simulated PlayerState or a configured error.
func (f *FakePlayer) RefreshState(_ context.Context) (PlayerState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refreshErr != nil {
		return f.state, f.refreshErr
	}
	if !f.state.Loaded {
		return f.state, errors.New("media not loaded")
	}
	return f.state, nil
}

// State returns the current simulated PlayerState snapshot.
func (f *FakePlayer) State() PlayerState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

// Events returns the simulated event stream.
func (f *FakePlayer) Events() <-chan PlayerEvent {
	return f.events
}

// Close marks the player closed and closes its event channel.
func (f *FakePlayer) Close() error {
	f.closeOnce.Do(func() {
		f.mu.Lock()
		f.closed = true
		f.mu.Unlock()
		close(f.events)
	})
	return nil
}

// SetState mutates the simulated PlayerState in tests.
func (f *FakePlayer) SetState(fn func(*PlayerState)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(&f.state)
}

// SetRefreshError configures RefreshState to return err until cleared.
func (f *FakePlayer) SetRefreshError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshErr = err
}

// Emit sends an event into FakePlayer's Events channel.
func (f *FakePlayer) Emit(ev PlayerEvent) {
	f.events <- ev
}

// OSDMessages returns a copy of all recorded ShowText calls.
func (f *FakePlayer) OSDMessages() []OSDMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.osd)
}

// SeekTargets returns all recorded seek target positions.
func (f *FakePlayer) SeekTargets() []float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.seeks)
}

// Closed reports whether Close was called.
func (f *FakePlayer) Closed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}
