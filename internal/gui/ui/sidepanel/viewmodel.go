// Package sidepanel implements the toggleable right-hand Queue and Lyrics panel.
package sidepanel

import (
	"slices"
	"sync"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

// QueueItem represents one row rendered in the personal or room queue list.
type QueueItem struct {
	EntryID string
	TrackID string
	Title   string
	Artist  string
	Active  bool
	Marked  bool
}

// RoomQueueOps connects room-queue editing actions when the client is inside a room.
type RoomQueueOps struct {
	Shuffle    func()
	Clear      func()
	Remove     func(entryID string)
	MarkInsert func(entryID string)
}

// State holds the observable Queue & Lyrics side-panel state.
type State struct {
	InRoom      bool
	CanEdit     bool
	QueueTitle  string
	Items       []QueueItem
	InsertAfter *string
	Lyrics      string
}

// ViewModel coordinates personal queue, room queue, and sidecar lyrics state.
type ViewModel struct {
	br   *bridge.Bridge
	ctrl *bridge.Controller

	mu        sync.RWMutex
	snap      bridge.PlaybackSnapshot
	roomState app.RoomState
	roomOps   *RoomQueueOps
	insertID  *string
	lyrics    string
	listeners []func(State)
}

// NewViewModel creates a sidepanel ViewModel subscribed to ctrl's playback and lyrics events.
func NewViewModel(br *bridge.Bridge, ctrl *bridge.Controller) *ViewModel {
	vm := &ViewModel{
		br:   br,
		ctrl: ctrl,
	}
	if ctrl != nil {
		ctrl.Subscribe(func(snap bridge.PlaybackSnapshot) {
			vm.mu.Lock()
			vm.snap = snap
			if !snap.InRoom {
				vm.insertID = nil
			}
			vm.mu.Unlock()
			vm.emit()
		})
		ctrl.SubscribeLyrics(func(_, text string) {
			vm.mu.Lock()
			vm.lyrics = text
			vm.mu.Unlock()
			vm.emit()
		})
	}
	return vm
}

// AttachRoomQueue binds room queue state and mutation callbacks when entering or updating a room.
func (vm *ViewModel) AttachRoomQueue(state app.RoomState, ops *RoomQueueOps) {
	vm.mu.Lock()
	vm.roomState = state
	vm.roomOps = ops
	vm.mu.Unlock()
	vm.emit()
}

// DetachRoomQueue clears room queue state upon leaving a room.
func (vm *ViewModel) DetachRoomQueue() {
	vm.mu.Lock()
	vm.roomState = app.RoomState{}
	vm.roomOps = nil
	vm.insertID = nil
	vm.mu.Unlock()
	vm.emit()
}

// InsertAfter returns the currently marked room insertion entry ID (nil = append at end).
func (vm *ViewModel) InsertAfter() *string {
	vm.mu.RLock()
	defer vm.mu.RUnlock()
	if vm.insertID == nil {
		return nil
	}
	cp := *vm.insertID
	return &cp
}

// State builds the current side-panel snapshot.
func (vm *ViewModel) State() State {
	vm.mu.RLock()
	defer vm.mu.RUnlock()
	return vm.buildStateLocked()
}

// Subscribe registers fn for side-panel state updates on the UI thread.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	st := vm.buildStateLocked()
	vm.mu.Unlock()
	fn(st)
}

func (vm *ViewModel) buildStateLocked() State {
	lyrics := vm.lyrics
	if lyrics == "" {
		lyrics = i18n.T("gui.lyrics_empty")
	}
	if vm.snap.InRoom {
		rs := vm.roomState
		var items []QueueItem
		if rs.Video != "" {
			title := rs.Title
			if title == "" {
				title = rs.Video
			}
			marked := vm.insertID != nil && *vm.insertID == ""
			items = append(items, QueueItem{
				EntryID: "",
				TrackID: rs.Video,
				Title:   title,
				Artist:  rs.Artist,
				Active:  true,
				Marked:  marked,
			})
		}
		for _, q := range rs.Queue {
			title := q.Title
			if title == "" {
				title = q.Video
			}
			marked := vm.insertID != nil && *vm.insertID == q.EntryID
			items = append(items, QueueItem{
				EntryID: q.EntryID,
				TrackID: q.Video,
				Title:   title,
				Artist:  q.Artist,
				Active:  false,
				Marked:  marked,
			})
		}
		var ins *string
		if vm.insertID != nil {
			cp := *vm.insertID
			ins = &cp
		}
		return State{
			InRoom:      true,
			CanEdit:     rs.QueueSupported && (rs.Owner || rs.CanControl),
			QueueTitle:  i18n.T("gui.side_room_queue"),
			Items:       items,
			InsertAfter: ins,
			Lyrics:      lyrics,
		}
	}

	items := make([]QueueItem, 0, len(vm.snap.Queue))
	for i, tr := range vm.snap.Queue {
		title := tr.Title
		if title == "" {
			title = tr.ID
		}
		items = append(items, QueueItem{
			TrackID: tr.ID,
			Title:   title,
			Artist:  tr.Artist,
			Active:  vm.snap.Playing && i == vm.snap.QueueCursor,
		})
	}
	return State{
		InRoom:     false,
		CanEdit:    len(items) > 0,
		QueueTitle: i18n.T("gui.side_queue"),
		Items:      items,
		Lyrics:     lyrics,
	}
}

func (vm *ViewModel) emit() {
	vm.mu.RLock()
	st := vm.buildStateLocked()
	subs := slices.Clone(vm.listeners)
	vm.mu.RUnlock()
	vm.br.UI(func() {
		for _, fn := range subs {
			fn(st)
		}
	})
}

// Shuffle shuffles the personal queue or active room queue.
func (vm *ViewModel) Shuffle() {
	vm.mu.RLock()
	inRoom := vm.snap.InRoom
	ops := vm.roomOps
	vm.mu.RUnlock()
	if inRoom {
		if ops != nil && ops.Shuffle != nil {
			ops.Shuffle()
		}
		return
	}
	if vm.ctrl != nil {
		vm.ctrl.ToggleShuffle()
	}
}

// Clear clears the personal queue or pending room queue.
func (vm *ViewModel) Clear() {
	vm.mu.RLock()
	inRoom := vm.snap.InRoom
	ops := vm.roomOps
	vm.mu.RUnlock()
	if inRoom {
		if ops != nil && ops.Clear != nil {
			ops.Clear()
		}
		return
	}
	if vm.ctrl != nil {
		vm.ctrl.ClearQueue()
	}
}

// PlayOrMarkItem plays item idx in personal mode, or toggles the insert-after mark in room mode.
func (vm *ViewModel) PlayOrMarkItem(idx int) {
	vm.mu.Lock()
	st := vm.buildStateLocked()
	if idx < 0 || idx >= len(st.Items) {
		vm.mu.Unlock()
		return
	}
	if st.InRoom {
		entryID := st.Items[idx].EntryID
		if vm.insertID != nil && *vm.insertID == entryID {
			vm.insertID = nil
		} else {
			vm.insertID = &entryID
		}
		ops := vm.roomOps
		vm.mu.Unlock()
		if ops != nil && ops.MarkInsert != nil {
			ops.MarkInsert(entryID)
		}
		vm.emit()
		return
	}
	vm.mu.Unlock()
	if vm.ctrl != nil {
		vm.ctrl.SelectQueueIndex(idx)
	}
}

// RemoveItem removes item idx from the personal queue or pending room queue.
func (vm *ViewModel) RemoveItem(idx int) {
	vm.mu.RLock()
	st := vm.buildStateLocked()
	ops := vm.roomOps
	vm.mu.RUnlock()
	if idx < 0 || idx >= len(st.Items) {
		return
	}
	if st.InRoom {
		item := st.Items[idx]
		if item.Active || item.EntryID == "" {
			return
		}
		if ops != nil && ops.Remove != nil {
			ops.Remove(item.EntryID)
		}
		return
	}
	if vm.ctrl != nil {
		vm.ctrl.RemoveQueueIndex(idx)
	}
}
