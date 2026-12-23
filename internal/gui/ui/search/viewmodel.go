// Package search implements the Search screen view model and virtualized Fyne UI.
package search

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

// Row pairs one search result with local/downloaded library markers.
type Row struct {
	Track      youtube.Result
	Downloaded bool
	Local      bool
}

// State describes the Search screen's observable state.
type State struct {
	Query     string
	LocalOnly bool
	Loading   bool
	Status    string
	Rows      []Row
	Playlists []string
}

// ViewModel manages search queries, badge resolution, and row actions off the UI thread.
type ViewModel struct {
	br   *bridge.Bridge
	ctrl *bridge.Controller

	mu        sync.RWMutex
	seq       int
	rawTracks []youtube.Result
	state     State
	listeners []func(State)
}

// NewViewModel creates a Search ViewModel connected to br and ctrl.
func NewViewModel(br *bridge.Bridge, ctrl *bridge.Controller) *ViewModel {
	vm := &ViewModel{
		br:   br,
		ctrl: ctrl,
		state: State{
			Status: i18n.T("gui.search_empty"),
		},
	}
	if ctrl != nil {
		ctrl.SubscribeBadges(vm.RefreshBadges)
	}
	return vm
}

// State returns a snapshot of the Search screen state.
func (vm *ViewModel) State() State {
	vm.mu.RLock()
	defer vm.mu.RUnlock()
	st := vm.state
	st.Rows = slices.Clone(vm.state.Rows)
	st.Playlists = slices.Clone(vm.state.Playlists)
	return st
}

// Subscribe registers fn for state updates on the UI thread and delivers the initial state immediately.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := vm.state
	cur.Rows = slices.Clone(cur.Rows)
	cur.Playlists = slices.Clone(cur.Playlists)
	vm.mu.Unlock()
	fn(cur)
}

func (vm *ViewModel) emit() {
	vm.mu.RLock()
	snap := vm.state
	snap.Rows = slices.Clone(snap.Rows)
	snap.Playlists = slices.Clone(snap.Playlists)
	subs := slices.Clone(vm.listeners)
	vm.mu.RUnlock()
	vm.br.UI(func() {
		for _, fn := range subs {
			fn(snap)
		}
	})
}

// SetLocalOnly toggles local-library-only searching.
func (vm *ViewModel) SetLocalOnly(localOnly bool) {
	vm.mu.Lock()
	changed := vm.state.LocalOnly != localOnly
	vm.state.LocalOnly = localOnly
	q := vm.state.Query
	vm.mu.Unlock()
	if changed && (strings.TrimSpace(q) != "" || localOnly) {
		vm.Submit(q)
	}
}

// Submit runs a YouTube or local search query asynchronously.
func (vm *ViewModel) Submit(query string) {
	query = strings.TrimSpace(query)
	vm.mu.Lock()
	localOnly := vm.state.LocalOnly
	if query == "" && !localOnly {
		vm.state.Query = ""
		vm.state.Loading = false
		vm.state.Rows = nil
		vm.rawTracks = nil
		vm.state.Status = i18n.T("gui.search_empty")
		vm.mu.Unlock()
		vm.emit()
		return
	}
	vm.seq++
	seq := vm.seq
	vm.state.Query = query
	vm.state.Loading = true
	vm.state.Status = i18n.T("gui.search_running")
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		var tracks []youtube.Result
		var err error
		if localOnly {
			tracks, err = svc.SearchLocal(ctx, query)
		} else {
			tracks, err = svc.Search(ctx, query, 0)
		}
		downloaded, local, _ := svc.TrackBadges(ctx)
		pls, _ := svc.Playlists(ctx)
		names := make([]string, 0, len(pls))
		for _, p := range pls {
			names = append(names, p.Name)
		}

		vm.mu.Lock()
		if vm.seq != seq {
			vm.mu.Unlock()
			return
		}
		vm.state.Loading = false
		vm.state.Playlists = names
		if err != nil {
			vm.state.Status = err.Error()
			vm.mu.Unlock()
			vm.emit()
			return
		}
		vm.rawTracks = slices.Clone(tracks)
		vm.state.Rows = buildRows(tracks, downloaded, local)
		vm.state.Status = i18n.T("gui.search_count", len(vm.state.Rows))
		vm.mu.Unlock()
		vm.emit()
	})
}

// RefreshBadges updates Downloaded/Local row markers from the SQLite library.
func (vm *ViewModel) RefreshBadges() {
	if vm.br == nil || vm.br.Service() == nil {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		downloaded, local, err := vm.br.Service().TrackBadges(ctx)
		pls, _ := vm.br.Service().Playlists(ctx)
		if err != nil {
			return
		}
		names := make([]string, 0, len(pls))
		for _, p := range pls {
			names = append(names, p.Name)
		}
		vm.mu.Lock()
		vm.state.Playlists = names
		if len(vm.rawTracks) > 0 {
			vm.state.Rows = buildRows(vm.rawTracks, downloaded, local)
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

func buildRows(tracks []youtube.Result, downloaded, local map[string]bool) []Row {
	rows := make([]Row, 0, len(tracks))
	for _, tr := range tracks {
		isLocal := local[tr.ID] || localmedia.IsLocalID(tr.ID)
		rows = append(rows, Row{
			Track:      tr,
			Local:      isLocal,
			Downloaded: !isLocal && downloaded[tr.ID],
		})
	}
	return rows
}

// PlayRow replaces the personal queue with the current results starting at idx and plays immediately.
func (vm *ViewModel) PlayRow(idx int) {
	vm.mu.RLock()
	tracks := slices.Clone(vm.rawTracks)
	vm.mu.RUnlock()
	if idx < 0 || idx >= len(tracks) || vm.ctrl == nil {
		return
	}
	vm.ctrl.PlayList(tracks, idx)
}

// QueueRow appends row idx to the personal queue (or room queue when connected to a room).
func (vm *ViewModel) QueueRow(idx int) {
	vm.mu.RLock()
	if idx < 0 || idx >= len(vm.rawTracks) {
		vm.mu.RUnlock()
		return
	}
	tr := vm.rawTracks[idx]
	vm.mu.RUnlock()
	if vm.ctrl != nil {
		vm.ctrl.AppendToQueue(tr)
	}
}

// DownloadRow queues row idx for background audio download.
func (vm *ViewModel) DownloadRow(idx int) {
	vm.mu.RLock()
	if idx < 0 || idx >= len(vm.rawTracks) {
		vm.mu.RUnlock()
		return
	}
	tr := vm.rawTracks[idx]
	vm.mu.RUnlock()
	if vm.ctrl != nil {
		vm.ctrl.EnqueueDownload(tr)
	}
}

// AddRowToPlaylist adds row idx to playlistName (creating playlistName first if createNew is true).
func (vm *ViewModel) AddRowToPlaylist(idx int, playlistName string, createNew bool) {
	playlistName = strings.TrimSpace(playlistName)
	vm.mu.RLock()
	if playlistName == "" || idx < 0 || idx >= len(vm.rawTracks) {
		vm.mu.RUnlock()
		return
	}
	tr := vm.rawTracks[idx]
	vm.mu.RUnlock()

	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		if createNew {
			if err := svc.CreatePlaylist(ctx, playlistName); err != nil {
				vm.setStatus(err.Error())
				return
			}
		}
		if err := svc.AddToPlaylist(ctx, playlistName, tr.ID); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.playlist_updated"))
		vm.RefreshBadges()
	})
}

func (vm *ViewModel) setStatus(msg string) {
	vm.mu.Lock()
	vm.state.Status = msg
	vm.mu.Unlock()
	vm.emit()
}
