package library

import (
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
	corelib "github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/gui/ui/playerbar"
)

// View renders the 3-tab Library screen (Playlists, My YouTube Playlists, Local Music & Downloads).
type View struct {
	vm     *ViewModel
	win    fyne.Window
	root   fyne.CanvasObject
	status *widget.Label
	state  State

	allFilter   *widget.Entry
	allList     *widget.List
	allFiltered []TrackRow

	plList      *widget.List
	plTrackList *widget.List
	plTitle     *widget.Label
	offlineChk  *widget.Check
	syncBtn     *widget.Button
	deleteBtn   *widget.Button
	exportBtn   *widget.Button
	syncingChk  bool

	accHint      *widget.Label
	accList      *widget.List
	accTrackList *widget.List

	folderList   *widget.List
	downloadList *widget.List
	localList    *widget.List
}

// NewView builds the Library screen widget tree bound to vm.
func NewView(vm *ViewModel, win fyne.Window) *View {
	v := &View{
		vm:      vm,
		win:     win,
		status:  widget.NewLabel(""),
		plTitle: widget.NewLabelWithStyle(i18n.T("gui.library_select_playlist"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		accHint: widget.NewLabel(i18n.T("gui.library_account_disabled")),
	}
	v.status.Truncation = fyne.TextTruncateEllipsis

	tabs := container.NewAppTabs(
		container.NewTabItem(i18n.T("gui.library_all_tracks"), v.buildAllTracksTab()),
		container.NewTabItem(i18n.T("gui.library_playlists"), v.buildPlaylistsTab()),
		container.NewTabItem(i18n.T("gui.library_account"), v.buildAccountTab()),
		container.NewTabItem(i18n.T("gui.library_local"), v.buildLocalAndDownloadsTab()),
	)
	v.root = container.NewBorder(nil, container.NewPadded(v.status), nil, nil, tabs)

	vm.Subscribe(v.applyState)
	vm.Refresh()
	return v
}

// Object returns the root CanvasObject for the Library screen.
func (v *View) Object() fyne.CanvasObject { return v.root }

func (v *View) buildAllTracksTab() fyne.CanvasObject {
	v.allFilter = widget.NewEntry()
	v.allFilter.SetPlaceHolder(i18n.T("gui.library_filter_placeholder"))
	v.allFilter.OnChanged = func(_ string) {
		v.rebuildAllFilter()
	}

	playAllBtn := widget.NewButtonWithIcon(i18n.T("gui.library_play_all"), theme.MediaPlayIcon(), func() {
		v.vm.PlayLibraryRows(v.allFiltered, 0, false)
	})
	shuffleAllBtn := widget.NewButtonWithIcon(i18n.T("gui.library_shuffle_all"), theme.MediaReplayIcon(), func() {
		v.vm.PlayLibraryRows(v.allFiltered, 0, true)
	})
	refreshBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_refresh"), theme.ViewRefreshIcon(), func() {
		v.vm.Refresh()
	})

	v.allList = widget.NewList(
		func() int { return len(v.allFiltered) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Track")
			lbl.Truncation = fyne.TextTruncateEllipsis
			play := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
			q := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
			pl := widget.NewButtonWithIcon("", theme.FolderNewIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(play, q, pl), lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.allFiltered) {
				return
			}
			row := v.allFiltered[idx]
			border := obj.(*fyne.Container)
			border.Objects[0].(*widget.Label).SetText(formatTrackRow(row))
			btns := border.Objects[1].(*fyne.Container)
			rowIdx := idx
			btns.Objects[0].(*widget.Button).OnTapped = func() {
				v.vm.PlayLibraryRows(v.allFiltered, rowIdx, false)
			}
			btns.Objects[1].(*widget.Button).OnTapped = func() {
				v.vm.QueueTrack(row.Track)
			}
			btns.Objects[2].(*widget.Button).OnTapped = func() {
				v.promptAddTrackToPlaylist(row.Track.ID)
			}
		},
	)

	top := container.NewBorder(nil, nil, nil, container.NewHBox(playAllBtn, shuffleAllBtn, refreshBtn), v.allFilter)
	return container.NewPadded(container.NewBorder(top, nil, nil, nil, v.allList))
}

func (v *View) rebuildAllFilter() {
	query := ""
	if v.allFilter != nil {
		query = strings.ToLower(strings.TrimSpace(v.allFilter.Text))
	}
	if query == "" {
		v.allFiltered = append([]TrackRow(nil), v.state.LibraryTracks...)
	} else {
		filtered := make([]TrackRow, 0, len(v.state.LibraryTracks))
		for _, r := range v.state.LibraryTracks {
			hay := strings.ToLower(r.Track.Title + " " + r.Track.Artist + " " + r.Track.Album)
			if strings.Contains(hay, query) {
				filtered = append(filtered, r)
			}
		}
		v.allFiltered = filtered
	}
	if v.allList != nil {
		v.allList.Refresh()
	}
}

func (v *View) promptAddTrackToPlaylist(trackID string) {
	if v.win == nil || trackID == "" {
		return
	}
	names := make([]string, 0, len(v.state.Playlists))
	for _, p := range v.state.Playlists {
		names = append(names, p.Name)
	}
	if len(names) == 0 {
		return
	}
	sel := widget.NewSelect(names, nil)
	sel.SetSelectedIndex(0)
	dialog.ShowCustomConfirm(
		i18n.T("gui.btn_playlist_add"),
		i18n.T("gui.btn_save"),
		i18n.T("gui.btn_cancel"),
		sel,
		func(ok bool) {
			if ok && sel.Selected != "" {
				v.vm.AddTrackToPlaylist(sel.Selected, trackID)
			}
		},
		v.win,
	)
}

func (v *View) buildPlaylistsTab() fyne.CanvasObject {
	newEntry := widget.NewEntry()
	newEntry.SetPlaceHolder(i18n.T("gui.library_new_name"))
	createBtn := widget.NewButtonWithIcon(i18n.T("gui.library_create"), theme.ContentAddIcon(), func() {
		v.vm.CreatePlaylist(newEntry.Text)
		newEntry.SetText("")
	})

	importEntry := widget.NewEntry()
	importEntry.SetPlaceHolder(i18n.T("gui.library_import_placeholder"))
	importOffline := widget.NewCheck(i18n.T("gui.library_offline_toggle"), nil)
	importBtn := widget.NewButtonWithIcon(i18n.T("gui.library_import"), theme.DownloadIcon(), func() {
		v.vm.ImportPlaylist(importEntry.Text, "", importOffline.Checked)
		importEntry.SetText("")
	})

	v.plList = widget.NewList(
		func() int { return len(v.state.Playlists) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Playlist")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return lbl
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Playlists) {
				return
			}
			p := v.state.Playlists[idx]
			mode := i18n.T("gui.badge_streaming")
			if p.Offline {
				mode = i18n.T("gui.badge_offline")
			}
			src := ""
			if p.Source == "youtube" {
				src = " · YT"
			}
			obj.(*widget.Label).SetText(fmt.Sprintf("%s (%d) · [%s]%s", p.Name, p.Count, mode, src))
		},
	)
	v.plList.OnSelected = func(idx widget.ListItemID) {
		if idx >= 0 && idx < len(v.state.Playlists) {
			v.vm.SelectPlaylist(v.state.Playlists[idx].Name)
		}
	}

	leftTop := container.NewVBox(
		container.NewBorder(nil, nil, nil, createBtn, newEntry),
		container.NewBorder(nil, nil, nil, importBtn, importEntry),
		importOffline,
		widget.NewSeparator(),
	)
	leftPane := container.NewBorder(leftTop, nil, nil, nil, v.plList)

	// Right pane: playlist controls + virtualized track list.
	playBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_play"), theme.MediaPlayIcon(), func() {
		v.vm.PlaySelectedPlaylist(0, false)
	})
	shuffleBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_shuffle"), theme.MediaReplayIcon(), func() {
		v.vm.PlaySelectedPlaylist(0, true)
	})
	v.offlineChk = widget.NewCheck(i18n.T("gui.library_offline_toggle"), func(checked bool) {
		if !v.syncingChk {
			v.vm.SetSelectedPlaylistOffline(checked)
		}
	})
	v.syncBtn = widget.NewButtonWithIcon(i18n.T("gui.library_sync"), theme.ViewRefreshIcon(), func() {
		v.vm.SyncSelectedPlaylist()
	})
	v.exportBtn = widget.NewButtonWithIcon(i18n.T("gui.library_export"), theme.DocumentSaveIcon(), v.promptExportM3U)
	v.deleteBtn = widget.NewButtonWithIcon(i18n.T("gui.btn_delete"), theme.DeleteIcon(), v.confirmDeletePlaylist)

	addTrackEntry := widget.NewEntry()
	addTrackEntry.SetPlaceHolder(i18n.T("tui.room_track_prompt"))
	addTrackBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_playlist_add"), theme.ContentAddIcon(), func() {
		v.vm.AddTrackToSelectedPlaylist(addTrackEntry.Text)
		addTrackEntry.SetText("")
	})

	v.plTrackList = widget.NewList(
		func() int { return len(v.state.PlaylistTracks) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Track")
			lbl.Truncation = fyne.TextTruncateEllipsis
			play := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
			q := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
			dl := widget.NewButtonWithIcon("", theme.DownloadIcon(), nil)
			rm := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(play, q, dl, rm), lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.PlaylistTracks) {
				return
			}
			row := v.state.PlaylistTracks[idx]
			border := obj.(*fyne.Container)
			border.Objects[0].(*widget.Label).SetText(formatTrackRow(row))
			btns := border.Objects[1].(*fyne.Container)
			rowIdx := idx
			btns.Objects[0].(*widget.Button).OnTapped = func() { v.vm.PlaySelectedPlaylist(rowIdx, false) }
			btns.Objects[1].(*widget.Button).OnTapped = func() { v.vm.QueueTrack(row.Track) }
			dlBtn := btns.Objects[2].(*widget.Button)
			if row.Local || row.Downloaded {
				dlBtn.Disable()
			} else {
				dlBtn.Enable()
				dlBtn.OnTapped = func() { v.vm.DownloadTrack(row.Track) }
			}
			btns.Objects[3].(*widget.Button).OnTapped = func() { v.vm.RemoveTrackFromSelected(row.Track.ID) }
		},
	)

	rightTop := container.NewVBox(
		v.plTitle,
		container.NewHBox(playBtn, shuffleBtn, v.offlineChk, v.syncBtn, v.exportBtn, v.deleteBtn),
		container.NewBorder(nil, nil, nil, addTrackBtn, addTrackEntry),
		widget.NewSeparator(),
	)
	rightPane := container.NewBorder(rightTop, nil, nil, nil, v.plTrackList)

	split := container.NewHSplit(container.NewPadded(leftPane), container.NewPadded(rightPane))
	split.Offset = 0.34
	return split
}

func (v *View) buildAccountTab() fyne.CanvasObject {
	refreshBtn := widget.NewButtonWithIcon(i18n.T("gui.library_account_refresh"), theme.ViewRefreshIcon(), func() {
		v.vm.RefreshAccountPlaylists()
	})
	v.accList = widget.NewList(
		func() int { return len(v.state.AccountPlaylists) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("YouTube Playlist")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return lbl
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx >= 0 && idx < len(v.state.AccountPlaylists) {
				obj.(*widget.Label).SetText(v.state.AccountPlaylists[idx].Title)
			}
		},
	)
	v.accList.OnSelected = func(idx widget.ListItemID) {
		if idx >= 0 && idx < len(v.state.AccountPlaylists) {
			v.vm.SelectAccountPlaylist(v.state.AccountPlaylists[idx].ID)
		}
	}

	playAllBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_play"), theme.MediaPlayIcon(), func() {
		v.vm.PlayAccountTracks(0, false)
	})
	shuffleBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_shuffle"), theme.MediaReplayIcon(), func() {
		v.vm.PlayAccountTracks(0, true)
	})
	dlAllBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_download_all"), theme.DownloadIcon(), func() {
		v.vm.DownloadAllAccountTracks()
	})

	v.accTrackList = widget.NewList(
		func() int { return len(v.state.AccountTracks) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Track")
			lbl.Truncation = fyne.TextTruncateEllipsis
			play := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
			q := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
			dl := widget.NewButtonWithIcon("", theme.DownloadIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(play, q, dl), lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.AccountTracks) {
				return
			}
			row := v.state.AccountTracks[idx]
			border := obj.(*fyne.Container)
			border.Objects[0].(*widget.Label).SetText(formatTrackRow(row))
			btns := border.Objects[1].(*fyne.Container)
			rowIdx := idx
			btns.Objects[0].(*widget.Button).OnTapped = func() { v.vm.PlayAccountTracks(rowIdx, false) }
			btns.Objects[1].(*widget.Button).OnTapped = func() { v.vm.QueueTrack(row.Track) }
			dlBtn := btns.Objects[2].(*widget.Button)
			if row.Downloaded || row.Local {
				dlBtn.Disable()
			} else {
				dlBtn.Enable()
				dlBtn.OnTapped = func() { v.vm.DownloadTrack(row.Track) }
			}
		},
	)

	left := container.NewBorder(container.NewVBox(refreshBtn, v.accHint, widget.NewSeparator()), nil, nil, nil, v.accList)
	right := container.NewBorder(container.NewVBox(container.NewHBox(playAllBtn, shuffleBtn, dlAllBtn), widget.NewSeparator()), nil, nil, nil, v.accTrackList)
	split := container.NewHSplit(container.NewPadded(left), container.NewPadded(right))
	split.Offset = 0.34
	return split
}

func (v *View) buildLocalAndDownloadsTab() fyne.CanvasObject {
	folderEntry := widget.NewEntry()
	folderEntry.SetPlaceHolder(i18n.T("gui.library_folder_placeholder"))
	addFolderBtn := widget.NewButtonWithIcon(i18n.T("gui.library_folder_add"), theme.FolderNewIcon(), func() {
		v.vm.AddLocalFolder(folderEntry.Text)
		folderEntry.SetText("")
	})
	scanBtn := widget.NewButtonWithIcon(i18n.T("gui.library_folder_scan"), theme.ViewRefreshIcon(), func() {
		v.vm.ScanLocalFolders()
	})

	v.folderList = widget.NewList(
		func() int { return len(v.state.LocalFolders) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("/path")
			lbl.Truncation = fyne.TextTruncateEllipsis
			rm := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			return container.NewBorder(nil, nil, nil, rm, lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.LocalFolders) {
				return
			}
			folder := v.state.LocalFolders[idx]
			border := obj.(*fyne.Container)
			border.Objects[0].(*widget.Label).SetText(folder)
			border.Objects[1].(*widget.Button).OnTapped = func() { v.vm.RemoveLocalFolder(folder) }
		},
	)

	v.downloadList = widget.NewList(
		func() int { return len(v.state.Downloads) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Download job")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return lbl
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Downloads) {
				return
			}
			job := v.state.Downloads[idx]
			var status string
			switch job.Status {
			case "queued":
				status = i18n.T("tui.job_queued")
			case "running":
				if job.Progress != "" {
					status = i18n.T("tui.job_downloading_progress", job.Progress)
				} else {
					status = i18n.T("tui.job_downloading")
				}
			case "done":
				status = i18n.T("tui.job_done")
			case "failed":
				status = i18n.T("tui.job_failed", job.Err)
			}
			obj.(*widget.Label).SetText(fmt.Sprintf("%s — %s", job.Title, status))
		},
	)

	foldersBox := container.NewBorder(
		container.NewVBox(
			widget.NewLabelWithStyle(i18n.T("gui.library_folders_header"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewBorder(nil, nil, nil, container.NewHBox(addFolderBtn, scanBtn), folderEntry),
		),
		nil, nil, nil,
		v.folderList,
	)
	downloadsBox := container.NewBorder(
		widget.NewLabelWithStyle(i18n.T("gui.library_downloads_header"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		nil, nil, nil,
		v.downloadList,
	)
	leftSplit := container.NewVSplit(foldersBox, downloadsBox)
	leftSplit.Offset = 0.5

	v.localList = widget.NewList(
		func() int { return len(v.state.LibraryTracks) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Track")
			lbl.Truncation = fyne.TextTruncateEllipsis
			play := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
			q := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(play, q), lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.LibraryTracks) {
				return
			}
			row := v.state.LibraryTracks[idx]
			border := obj.(*fyne.Container)
			border.Objects[0].(*widget.Label).SetText(formatTrackRow(row))
			btns := border.Objects[1].(*fyne.Container)
			rowIdx := idx
			btns.Objects[0].(*widget.Button).OnTapped = func() { v.vm.PlayLibraryTrack(rowIdx) }
			btns.Objects[1].(*widget.Button).OnTapped = func() { v.vm.QueueTrack(row.Track) }
		},
	)

	split := container.NewHSplit(container.NewPadded(leftSplit), container.NewPadded(v.localList))
	split.Offset = 0.40
	return split
}

func (v *View) applyState(st State) {
	v.state = st
	v.status.SetText(st.Status)

	var activePL *corelib.Playlist
	for i := range st.Playlists {
		if st.Playlists[i].Name == st.SelectedPlaylist {
			activePL = &st.Playlists[i]
			break
		}
	}
	v.syncingChk = true
	if activePL == nil {
		v.plTitle.SetText(i18n.T("gui.library_select_playlist"))
		v.offlineChk.SetChecked(false)
		v.offlineChk.Disable()
		v.syncBtn.Disable()
		v.exportBtn.Disable()
		v.deleteBtn.Disable()
	} else {
		v.plTitle.SetText(activePL.Name)
		v.offlineChk.Enable()
		v.offlineChk.SetChecked(activePL.Offline)
		if activePL.Source == "youtube" {
			v.syncBtn.Enable()
		} else {
			v.syncBtn.Disable()
		}
		v.exportBtn.Enable()
		v.deleteBtn.Enable()
	}
	v.syncingChk = false

	if st.AccountEnabled {
		v.accHint.Hide()
	} else {
		v.accHint.SetText(i18n.T("gui.library_account_disabled"))
		v.accHint.Show()
	}

	v.rebuildAllFilter()
	v.plList.Refresh()
	v.plTrackList.Refresh()
	v.accList.Refresh()
	v.accTrackList.Refresh()
	v.folderList.Refresh()
	v.downloadList.Refresh()
	v.localList.Refresh()
}

func (v *View) confirmDeletePlaylist() {
	name := v.state.SelectedPlaylist
	if name == "" || v.win == nil {
		return
	}
	dialog.ShowConfirm(
		i18n.T("gui.btn_delete"),
		i18n.T("gui.library_delete_confirm", name),
		func(ok bool) {
			if ok {
				v.vm.DeleteSelectedPlaylist()
			}
		},
		v.win,
	)
}

func (v *View) promptExportM3U() {
	name := v.state.SelectedPlaylist
	if name == "" || v.win == nil {
		return
	}
	pathEntry := widget.NewEntry()
	home, _ := filepath.Abs(".")
	pathEntry.SetText(filepath.Join(home, name+".m3u"))
	dialog.ShowCustomConfirm(
		i18n.T("gui.library_export"),
		i18n.T("gui.btn_save"),
		i18n.T("gui.btn_cancel"),
		pathEntry,
		func(ok bool) {
			if ok && strings.TrimSpace(pathEntry.Text) != "" {
				v.vm.ExportSelectedPlaylistM3U(pathEntry.Text)
			}
		},
		v.win,
	)
}

func formatTrackRow(row TrackRow) string {
	title := row.Track.Title
	if title == "" {
		title = row.Track.ID
	}
	var parts []string
	parts = append(parts, title)
	if row.Track.Artist != "" {
		parts = append(parts, row.Track.Artist)
	}
	if row.Track.Duration > 0 {
		parts = append(parts, playerbar.FormatClock(row.Track.Duration))
	}
	if row.Local {
		parts = append(parts, "["+i18n.T("gui.badge_local")+"]")
	} else if row.Downloaded {
		parts = append(parts, "["+i18n.T("gui.badge_downloaded")+"]")
	}
	return strings.Join(parts, " · ")
}
