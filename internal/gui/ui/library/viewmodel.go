// Package library implements the Library screen view model and Fyne UI for playlists,
// YouTube account playlists, local music folders, and downloads.
package library

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/kaset-player/kaset/internal/core/i18n"
	corelib "github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

// TrackRow pairs a track with Downloaded / Local badges.
type TrackRow struct {
	Track      youtube.Result
	Downloaded bool
	Local      bool
}

// State holds the observable Library screen state across Playlists, My YouTube, and Local/Downloads.
type State struct {
	Status string

	Playlists        []corelib.Playlist
	SelectedPlaylist string
	PlaylistTracks   []TrackRow

	AccountEnabled   bool
	AccountLoading   bool
	AccountPlaylists []youtube.AccountPlaylist
	SelectedAccount  string
	AccountTracks    []TrackRow

	LocalFolders  []string
	LibraryTracks []TrackRow
	Downloads     []bridge.DownloadJob
}

// ViewModel coordinates playlist CRUD, YouTube Music import/sync, M3U export, account playlists,
// local folders, and download tracking over core/app.
type ViewModel struct {
	br   *bridge.Bridge
	ctrl *bridge.Controller

	mu        sync.RWMutex
	state     State
	listeners []func(State)
}

// NewViewModel creates a Library ViewModel and subscribes to download and badge updates.
func NewViewModel(br *bridge.Bridge, ctrl *bridge.Controller) *ViewModel {
	vm := &ViewModel{
		br:   br,
		ctrl: ctrl,
	}
	if ctrl != nil {
		ctrl.SubscribeDownloads(func(jobs []bridge.DownloadJob) {
			vm.mu.Lock()
			vm.state.Downloads = slices.Clone(jobs)
			vm.mu.Unlock()
			vm.emit()
		})
		ctrl.SubscribeBadges(vm.Refresh)
	}
	return vm
}

// State returns a snapshot of the Library screen state.
func (vm *ViewModel) State() State {
	vm.mu.RLock()
	defer vm.mu.RUnlock()
	return cloneState(vm.state)
}

// Subscribe registers fn for Library state updates on the UI thread.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := cloneState(vm.state)
	vm.mu.Unlock()
	fn(cur)
}

func cloneState(s State) State {
	s.Playlists = slices.Clone(s.Playlists)
	s.PlaylistTracks = slices.Clone(s.PlaylistTracks)
	s.AccountPlaylists = slices.Clone(s.AccountPlaylists)
	s.AccountTracks = slices.Clone(s.AccountTracks)
	s.LocalFolders = slices.Clone(s.LocalFolders)
	s.LibraryTracks = slices.Clone(s.LibraryTracks)
	s.Downloads = slices.Clone(s.Downloads)
	return s
}

func (vm *ViewModel) emit() {
	vm.mu.RLock()
	snap := cloneState(vm.state)
	subs := slices.Clone(vm.listeners)
	vm.mu.RUnlock()
	vm.br.UI(func() {
		for _, fn := range subs {
			fn(snap)
		}
	})
}

func (vm *ViewModel) setStatus(msg string) {
	vm.mu.Lock()
	vm.state.Status = msg
	vm.mu.Unlock()
	vm.emit()
}

// Refresh reloads playlists, selected playlist tracks, cached account playlists, local folders, and downloaded tracks.
func (vm *ViewModel) Refresh() {
	if vm.br == nil || vm.br.Service() == nil {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		pls, err := svc.Playlists(ctx)
		if err != nil {
			vm.setStatus(err.Error())
			return
		}
		downloaded, local, _ := svc.TrackBadges(ctx)
		folders, _ := svc.LocalFolders(ctx)
		libTracks, _ := svc.LibraryResults(ctx)
		catalog, _ := svc.AccountPlaylists(ctx, false)

		vm.mu.Lock()
		selected := vm.state.SelectedPlaylist
		stillExists := false
		for _, p := range pls {
			if p.Name == selected {
				stillExists = true
				break
			}
		}
		if !stillExists {
			if len(pls) > 0 {
				selected = pls[0].Name
			} else {
				selected = ""
			}
			vm.state.SelectedPlaylist = selected
		}
		vm.mu.Unlock()

		var plRows []TrackRow
		if selected != "" {
			if trs, err := svc.PlaylistResults(ctx, selected); err == nil {
				plRows = decorateRows(trs, downloaded, local)
			}
		}

		vm.mu.Lock()
		vm.state.Playlists = pls
		vm.state.PlaylistTracks = plRows
		vm.state.LocalFolders = folders
		vm.state.LibraryTracks = decorateRows(libTracks, downloaded, local)
		vm.state.AccountEnabled = catalog.Enabled
		if len(catalog.Lists) > 0 || !catalog.Enabled {
			vm.state.AccountPlaylists = catalog.Lists
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

func decorateRows(tracks []youtube.Result, downloaded, local map[string]bool) []TrackRow {
	out := make([]TrackRow, 0, len(tracks))
	for _, tr := range tracks {
		isLocal := local[tr.ID] || localmedia.IsLocalID(tr.ID)
		out = append(out, TrackRow{
			Track:      tr,
			Local:      isLocal,
			Downloaded: !isLocal && downloaded[tr.ID],
		})
	}
	return out
}

// SelectPlaylist loads the tracks of playlist name.
func (vm *ViewModel) SelectPlaylist(name string) {
	vm.mu.Lock()
	vm.state.SelectedPlaylist = name
	vm.mu.Unlock()
	if name == "" {
		vm.emit()
		return
	}
	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		trs, err := svc.PlaylistResults(ctx, name)
		downloaded, local, _ := svc.TrackBadges(ctx)
		if err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		if vm.state.SelectedPlaylist == name {
			vm.state.PlaylistTracks = decorateRows(trs, downloaded, local)
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// CreatePlaylist creates an empty local playlist and selects it.
func (vm *ViewModel) CreatePlaylist(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().CreatePlaylist(ctx, name); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.SelectedPlaylist = name
		vm.state.Status = i18n.T("tui.playlist_updated")
		vm.mu.Unlock()
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// DeleteSelectedPlaylist removes the currently selected playlist without deleting audio files on disk.
func (vm *ViewModel) DeleteSelectedPlaylist() {
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().DeletePlaylist(ctx, name); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		if vm.state.SelectedPlaylist == name {
			vm.state.SelectedPlaylist = ""
			vm.state.PlaylistTracks = nil
		}
		vm.state.Status = i18n.T("tui.playlist_updated")
		vm.mu.Unlock()
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// ImportPlaylist imports a YouTube / YouTube Music playlist URL or ID.
func (vm *ViewModel) ImportPlaylist(input, customName string, offline bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}
	vm.setStatus(i18n.T("tui.offline_preparing"))
	vm.br.Go(func(ctx context.Context) {
		saved, err := vm.br.Service().ImportPlaylist(ctx, input, customName, offline)
		if err != nil && saved == "" {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.SelectedPlaylist = saved
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.Status = i18n.T("tui.playlist_updated")
		}
		vm.mu.Unlock()
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// SyncSelectedPlaylist syncs an imported YouTube playlist with upstream changes.
func (vm *ViewModel) SyncSelectedPlaylist() {
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		report, err := vm.br.Service().SyncPlaylist(ctx, name)
		if err != nil {
			vm.setStatus(err.Error())
		} else {
			vm.setStatus(strings.TrimSpace(i18n.T("cli.playlist_sync_output", report.Added, strings.Join(report.Missing, ", "))))
		}
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// SetSelectedPlaylistOffline toggles offline mode for the selected playlist.
func (vm *ViewModel) SetSelectedPlaylistOffline(offline bool) {
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" {
		return
	}
	if offline {
		vm.setStatus(i18n.T("tui.offline_preparing"))
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().SetPlaylistOffline(ctx, name, offline); err != nil {
			vm.setStatus(err.Error())
		} else {
			vm.setStatus(i18n.T("tui.playlist_updated"))
		}
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// AddTrackToSelectedPlaylist adds a YouTube URL/ID or local track ID to the selected playlist.
func (vm *ViewModel) AddTrackToSelectedPlaylist(input string) {
	input = strings.TrimSpace(input)
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" || input == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().AddToPlaylist(ctx, name, input); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.playlist_updated"))
		vm.SelectPlaylist(name)
	})
}

// RemoveTrackFromSelected removes trackID from the currently selected playlist.
func (vm *ViewModel) RemoveTrackFromSelected(trackID string) {
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" || trackID == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().RemoveFromPlaylist(ctx, name, trackID); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.playlist_updated"))
		vm.SelectPlaylist(name)
	})
}

// ExportSelectedPlaylistM3U exports the selected playlist as Extended M3U to destPath.
func (vm *ViewModel) ExportSelectedPlaylistM3U(destPath string) {
	destPath = strings.TrimSpace(destPath)
	vm.mu.RLock()
	name := vm.state.SelectedPlaylist
	vm.mu.RUnlock()
	if name == "" || destPath == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		var buf bytes.Buffer
		if err := vm.br.Service().ExportPlaylist(ctx, name, &buf); err != nil {
			vm.setStatus(err.Error())
			return
		}
		if err := os.WriteFile(destPath, buf.Bytes(), 0o600); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(destPath)
	})
}

// PlaySelectedPlaylist plays the selected playlist from startIdx (or shuffled when shuffle is true).
func (vm *ViewModel) PlaySelectedPlaylist(startIdx int, shuffle bool) {
	vm.mu.RLock()
	rows := slices.Clone(vm.state.PlaylistTracks)
	vm.mu.RUnlock()
	vm.playRows(rows, startIdx, shuffle)
}

// RefreshAccountPlaylists explicitly refreshes the 24h browser-cookie YouTube playlist catalog.
func (vm *ViewModel) RefreshAccountPlaylists() {
	vm.mu.Lock()
	vm.state.AccountLoading = true
	vm.state.Status = i18n.T("tui.account_playlist_loading")
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		cat, err := vm.br.Service().AccountPlaylists(ctx, true)
		vm.mu.Lock()
		vm.state.AccountLoading = false
		vm.state.AccountEnabled = cat.Enabled
		vm.state.AccountPlaylists = cat.Lists
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.Status = ""
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// SelectAccountPlaylist loads tracks from a user's browser-authenticated YouTube playlist.
func (vm *ViewModel) SelectAccountPlaylist(listID string) {
	if listID == "" {
		return
	}
	vm.mu.Lock()
	vm.state.SelectedAccount = listID
	vm.state.AccountLoading = true
	vm.state.Status = i18n.T("tui.account_playlist_loading")
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		trs, err := svc.AccountPlaylistTracks(ctx, listID)
		downloaded, local, _ := svc.TrackBadges(ctx)
		vm.mu.Lock()
		vm.state.AccountLoading = false
		if err != nil {
			vm.state.Status = err.Error()
		} else if vm.state.SelectedAccount == listID {
			vm.state.AccountTracks = decorateRows(trs, downloaded, local)
			vm.state.Status = ""
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// PlayAccountTracks plays the open YouTube account playlist.
func (vm *ViewModel) PlayAccountTracks(startIdx int, shuffle bool) {
	vm.mu.RLock()
	rows := slices.Clone(vm.state.AccountTracks)
	vm.mu.RUnlock()
	vm.playRows(rows, startIdx, shuffle)
}

// DownloadAllAccountTracks queues all tracks in the open YouTube account playlist for download.
func (vm *ViewModel) DownloadAllAccountTracks() {
	vm.mu.RLock()
	rows := slices.Clone(vm.state.AccountTracks)
	vm.mu.RUnlock()
	if vm.ctrl == nil {
		return
	}
	tracks := make([]youtube.Result, 0, len(rows))
	for _, r := range rows {
		tracks = append(tracks, r.Track)
	}
	vm.ctrl.EnqueueDownloads(tracks)
}

// AddLocalFolder registers dir for local music scanning and immediately scans.
func (vm *ViewModel) AddLocalFolder(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	vm.setStatus(i18n.T("tui.local_scanning"))
	vm.br.Go(func(ctx context.Context) {
		svc := vm.br.Service()
		if _, err := svc.AddLocalFolder(ctx, dir); err != nil {
			vm.setStatus(err.Error())
			return
		}
		summary, err := svc.ScanLocalFolders(ctx)
		if err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.local_scan_done", summary.Added, summary.Updated, summary.Skipped, summary.Missing))
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// RemoveLocalFolder unregisters dir without deleting any audio files on disk.
func (vm *ViewModel) RemoveLocalFolder(dir string) {
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().RemoveLocalFolder(ctx, dir); err != nil {
			vm.setStatus(err.Error())
			return
		}
		_, _ = vm.br.Service().ScanLocalFolders(ctx)
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// ScanLocalFolders rescans all registered local music folders.
func (vm *ViewModel) ScanLocalFolders() {
	vm.setStatus(i18n.T("tui.local_scanning"))
	vm.br.Go(func(ctx context.Context) {
		summary, err := vm.br.Service().ScanLocalFolders(ctx)
		if err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.local_scan_done", summary.Added, summary.Updated, summary.Skipped, summary.Missing))
		vm.Refresh()
		if vm.ctrl != nil {
			vm.ctrl.NotifyBadgesChanged()
		}
	})
}

// PlayLibraryTrack plays from the Downloaded & Local tracks catalog starting at idx.
func (vm *ViewModel) PlayLibraryTrack(idx int) {
	vm.mu.RLock()
	rows := slices.Clone(vm.state.LibraryTracks)
	vm.mu.RUnlock()
	vm.playRows(rows, idx, false)
}

// PlayLibraryRows plays a filtered or full slice of library tracks with optional shuffle.
func (vm *ViewModel) PlayLibraryRows(rows []TrackRow, startIdx int, shuffle bool) {
	vm.playRows(rows, startIdx, shuffle)
}

// AddTrackToPlaylist adds trackID to the named playlist.
func (vm *ViewModel) AddTrackToPlaylist(playlistName, trackID string) {
	playlistName = strings.TrimSpace(playlistName)
	trackID = strings.TrimSpace(trackID)
	if playlistName == "" || trackID == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().AddToPlaylist(ctx, playlistName, trackID); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.setStatus(i18n.T("tui.playlist_updated"))
		vm.Refresh()
	})
}

// QueueTrack appends track to the personal or room queue.
func (vm *ViewModel) QueueTrack(track youtube.Result) {
	if vm.ctrl != nil {
		vm.ctrl.AppendToQueue(track)
	}
}

// DownloadTrack queues track for background download.
func (vm *ViewModel) DownloadTrack(track youtube.Result) {
	if vm.ctrl != nil {
		vm.ctrl.EnqueueDownload(track)
	}
}

func (vm *ViewModel) playRows(rows []TrackRow, startIdx int, shuffle bool) {
	if len(rows) == 0 || vm.ctrl == nil {
		return
	}
	tracks := make([]youtube.Result, 0, len(rows))
	for _, r := range rows {
		tracks = append(tracks, r.Track)
	}
	if shuffle {
		vm.ctrl.PlayShuffled(tracks)
		return
	}
	vm.ctrl.PlayList(tracks, startIdx)
}
