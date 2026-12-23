package search

import (
	"image"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/gui/assets"
	"github.com/kaset-player/kaset/internal/gui/bridge"
	"github.com/kaset-player/kaset/internal/gui/ui/playerbar"
)

// View renders the Search screen using a virtualized widget.List.
type View struct {
	vm       *ViewModel
	br       *bridge.Bridge
	win      fyne.Window
	root     fyne.CanvasObject
	entry    *widget.Entry
	localChk *widget.Check
	status   *widget.Label
	list     *widget.List
	rows     []Row
	pls      []string
}

// NewView creates the Search screen widget hierarchy.
func NewView(vm *ViewModel, br *bridge.Bridge, win fyne.Window) *View {
	v := &View{
		vm:     vm,
		br:     br,
		win:    win,
		entry:  widget.NewEntry(),
		status: widget.NewLabel(i18n.T("gui.search_empty")),
	}
	v.entry.SetPlaceHolder(i18n.T("gui.search_placeholder"))
	v.entry.OnSubmitted = func(text string) {
		vm.Submit(text)
	}
	searchBtn := widget.NewButtonWithIcon(i18n.T("gui.search_button"), theme.SearchIcon(), func() {
		vm.Submit(v.entry.Text)
	})
	searchBtn.Importance = widget.HighImportance

	v.localChk = widget.NewCheck(i18n.T("gui.search_local_toggle"), func(checked bool) {
		vm.SetLocalOnly(checked)
	})

	v.list = widget.NewList(
		func() int { return len(v.rows) },
		v.createRowTemplate,
		v.updateRowItem,
	)
	v.list.OnSelected = func(id widget.ListItemID) {
		v.list.Unselect(id)
	}

	topBar := container.NewVBox(
		container.NewBorder(nil, nil, nil, searchBtn, v.entry),
		container.NewBorder(nil, nil, v.localChk, nil, v.status),
		widget.NewSeparator(),
	)
	v.root = container.NewBorder(container.NewPadded(topBar), nil, nil, nil, v.list)

	vm.Subscribe(func(st State) {
		v.rows = st.Rows
		v.pls = st.Playlists
		v.status.SetText(st.Status)
		v.list.Refresh()
	})
	return v
}

// Object returns the root CanvasObject for the Search screen.
func (v *View) Object() fyne.CanvasObject { return v.root }

// FocusSearch focuses the search query entry (bound to Ctrl+F).
func (v *View) FocusSearch() {
	if v.win != nil && v.entry != nil {
		v.win.Canvas().Focus(v.entry)
	}
}

func (v *View) createRowTemplate() fyne.CanvasObject {
	thumb := canvas.NewImageFromImage(assets.PlaceholderCover())
	thumb.FillMode = canvas.ImageFillContain
	thumb.SetMinSize(fyne.NewSquareSize(44))

	title := widget.NewLabelWithStyle("Title", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis
	meta := widget.NewLabel("Artist · 0:00")
	meta.Truncation = fyne.TextTruncateEllipsis

	playBtn := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
	queueBtn := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
	plBtn := widget.NewButtonWithIcon("", theme.FolderNewIcon(), nil)
	dlBtn := widget.NewButtonWithIcon("", theme.DownloadIcon(), nil)

	actions := container.NewHBox(playBtn, queueBtn, plBtn, dlBtn)
	textCol := container.NewVBox(title, meta)
	return container.NewBorder(nil, nil, container.NewPadded(thumb), actions, textCol)
}

func (v *View) updateRowItem(idx widget.ListItemID, obj fyne.CanvasObject) {
	if idx < 0 || idx >= len(v.rows) {
		return
	}
	row := v.rows[idx]
	border := obj.(*fyne.Container)
	// container.NewBorder order in Objects: [center(textCol), left(paddedThumb), right(actions)]
	textCol := border.Objects[0].(*fyne.Container)
	thumbPad := border.Objects[1].(*fyne.Container)
	actions := border.Objects[2].(*fyne.Container)

	titleLbl := textCol.Objects[0].(*widget.Label)
	metaLbl := textCol.Objects[1].(*widget.Label)
	thumbImg := thumbPad.Objects[0].(*canvas.Image)

	title := row.Track.Title
	if title == "" {
		title = row.Track.ID
	}
	titleLbl.SetText(title)

	var parts []string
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
	metaLbl.SetText(strings.Join(parts, " · "))

	if row.Local || v.br == nil {
		thumbImg.Image = assets.PlaceholderCover()
		thumbImg.Refresh()
	} else {
		trackID := row.Track.ID
		thumbImg.Image = v.br.Thumbnail(trackID, func(img image.Image) {
			if idx < len(v.rows) && v.rows[idx].Track.ID == trackID {
				thumbImg.Image = img
				thumbImg.Refresh()
			}
		})
		thumbImg.Refresh()
	}

	playBtn := actions.Objects[0].(*widget.Button)
	queueBtn := actions.Objects[1].(*widget.Button)
	plBtn := actions.Objects[2].(*widget.Button)
	dlBtn := actions.Objects[3].(*widget.Button)

	rowIdx := idx
	playBtn.OnTapped = func() { v.vm.PlayRow(rowIdx) }
	queueBtn.OnTapped = func() { v.vm.QueueRow(rowIdx) }
	plBtn.OnTapped = func() { v.showAddToPlaylistDialog(rowIdx) }
	if row.Local || row.Downloaded {
		dlBtn.Disable()
		dlBtn.OnTapped = nil
	} else {
		dlBtn.Enable()
		dlBtn.OnTapped = func() { v.vm.DownloadRow(rowIdx) }
	}
}

func (v *View) showAddToPlaylistDialog(rowIdx int) {
	if v.win == nil {
		return
	}
	sel := widget.NewSelect(v.pls, nil)
	newEntry := widget.NewEntry()
	newEntry.SetPlaceHolder(i18n.T("gui.library_new_name"))
	if len(v.pls) > 0 {
		sel.SetSelectedIndex(0)
	}
	form := container.NewVBox(
		widget.NewLabel(i18n.T("gui.btn_playlist_add")),
		sel,
		newEntry,
	)
	dialog.ShowCustomConfirm(
		i18n.T("gui.btn_playlist_add"),
		i18n.T("gui.btn_save"),
		i18n.T("gui.btn_cancel"),
		form,
		func(ok bool) {
			if !ok {
				return
			}
			if typed := strings.TrimSpace(newEntry.Text); typed != "" {
				v.vm.AddRowToPlaylist(rowIdx, typed, true)
				return
			}
			if sel.Selected != "" {
				v.vm.AddRowToPlaylist(rowIdx, sel.Selected, false)
			}
		},
		v.win,
	)
}
