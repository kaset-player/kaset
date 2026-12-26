// Package playerbar provides the persistent bottom playback bar view model and Fyne widget tree.
package playerbar

import (
	"fmt"
	"math"
	"sync"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// State holds the pure UI state for the persistent bottom player bar.
type State struct {
	TrackID    string
	Title      string
	Artist     string
	RoomName   string
	InRoom     bool
	Playing    bool
	Paused     bool
	ShowVideo  bool
	Shuffled   bool
	RepeatMode int
	Position   float64
	Duration   float64
	Volume     int
	CanPlay    bool
	CanPrev    bool
	CanNext    bool
	CanSeek    bool
	SideOpen   bool
}

// Actions binds user interactions from the player bar back to the application controller.
type Actions struct {
	OnPlayPause     func()
	OnPrev          func()
	OnNext          func()
	OnSeek          func(positionSeconds float64)
	OnVolume        func(volume int)
	OnToggleVideo   func()
	OnToggleShuffle func()
	OnCycleRepeat   func()
	OnToggleSide    func()
}

// ViewModel manages player bar state and formatting independently of Fyne windows.
type ViewModel struct {
	mu        sync.RWMutex
	state     State
	actions   Actions
	listeners []func(State)
}

// NewViewModel creates a player bar ViewModel with sensible defaults.
func NewViewModel(actions Actions) *ViewModel {
	return &ViewModel{
		state:   State{Volume: 70},
		actions: actions,
	}
}

// State returns a snapshot of the current player bar state.
func (vm *ViewModel) State() State {
	vm.mu.RLock()
	defer vm.mu.RUnlock()
	return vm.state
}

// Update replaces the player bar state and notifies subscribers.
func (vm *ViewModel) Update(next State) {
	next.Volume = min(100, max(0, next.Volume))
	if next.Position < 0 {
		next.Position = 0
	}
	if next.Duration < 0 {
		next.Duration = 0
	}
	vm.mu.Lock()
	vm.state = next
	subs := append([]func(State){}, vm.listeners...)
	vm.mu.Unlock()
	for _, fn := range subs {
		fn(next)
	}
}

// Subscribe registers fn to receive future state updates and immediately invokes it with the current state.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := vm.state
	vm.mu.Unlock()
	fn(cur)
}

// DisplayTitle formats the primary title line, falling back to a localized idle label.
func (s State) DisplayTitle() string {
	if s.Title == "" {
		return i18n.T("gui.player_nothing")
	}
	if s.Artist != "" {
		return s.Title + " — " + s.Artist
	}
	return s.Title
}

// RoomBadge formats the active listening room subtitle when connected to a room.
func (s State) RoomBadge() string {
	if !s.InRoom {
		return ""
	}
	name := s.RoomName
	if name == "" {
		name = "…"
	}
	return i18n.T("gui.player_in_room", name)
}

// ProgressRatio returns a normalized [0..1000] slider position for seek bars.
func (s State) ProgressRatio() float64 {
	if s.Duration <= 0 {
		return 0
	}
	ratio := (s.Position / s.Duration) * 1000
	return math.Min(1000, math.Max(0, ratio))
}

// TriggerPlayPause invokes OnPlayPause only when playback control is permitted.
func (vm *ViewModel) TriggerPlayPause() {
	st := vm.State()
	if !st.CanPlay || vm.actions.OnPlayPause == nil {
		return
	}
	vm.actions.OnPlayPause()
}

// TriggerPrev invokes OnPrev when permitted.
func (vm *ViewModel) TriggerPrev() {
	st := vm.State()
	if !st.CanPrev || vm.actions.OnPrev == nil {
		return
	}
	vm.actions.OnPrev()
}

// TriggerNext invokes OnNext when permitted.
func (vm *ViewModel) TriggerNext() {
	st := vm.State()
	if !st.CanNext || vm.actions.OnNext == nil {
		return
	}
	vm.actions.OnNext()
}

// TriggerToggleShuffle invokes OnToggleShuffle when not in a room.
func (vm *ViewModel) TriggerToggleShuffle() {
	st := vm.State()
	if st.InRoom || vm.actions.OnToggleShuffle == nil {
		return
	}
	vm.actions.OnToggleShuffle()
}

// TriggerCycleRepeat invokes OnCycleRepeat when not in a room.
func (vm *ViewModel) TriggerCycleRepeat() {
	st := vm.State()
	if st.InRoom || vm.actions.OnCycleRepeat == nil {
		return
	}
	vm.actions.OnCycleRepeat()
}

// TriggerSeekRatio converts a [0..1000] slider position into seconds and invokes OnSeek when permitted.
func (vm *ViewModel) TriggerSeekRatio(sliderVal float64) {
	st := vm.State()
	if !st.CanSeek || st.Duration <= 0 || vm.actions.OnSeek == nil {
		return
	}
	clamped := math.Min(1000, math.Max(0, sliderVal))
	vm.actions.OnSeek((clamped / 1000.0) * st.Duration)
}

// TriggerVolume updates volume locally (always permitted, even in guest rooms).
func (vm *ViewModel) TriggerVolume(vol int) {
	vol = min(100, max(0, vol))
	if vm.actions.OnVolume != nil {
		vm.actions.OnVolume(vol)
	}
}

// TriggerToggleVideo toggles the external mpv video window.
func (vm *ViewModel) TriggerToggleVideo() {
	if vm.actions.OnToggleVideo != nil {
		vm.actions.OnToggleVideo()
	}
}

// TriggerToggleSide toggles the Queue / Lyrics side panel.
func (vm *ViewModel) TriggerToggleSide() {
	if vm.actions.OnToggleSide != nil {
		vm.actions.OnToggleSide()
	}
}

// FormatClock formats seconds as m:ss or h:mm:ss.
func FormatClock(seconds float64) string {
	total := max(0, int(math.Round(seconds)))
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}
