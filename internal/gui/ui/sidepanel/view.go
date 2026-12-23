package sidepanel

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// View renders the tabbed Queue / Lyrics right-hand side panel.
type View struct {
	vm         *ViewModel
	tabs       *container.AppTabs
	queueTab   *container.TabItem
	shuffleBtn *widget.Button
	clearBtn   *widget.Button
	emptyLbl   *widget.Label
	list       *widget.List
	lyricsLbl  *widget.Label
	state      State
}

// NewView constructs the side-panel AppTabs widget bound to vm.
func NewView(vm *ViewModel) *View {
	v := &View{
		vm:        vm,
		emptyLbl:  widget.NewLabel(i18n.T("gui.queue_empty")),
		lyricsLbl: widget.NewLabel(i18n.T("gui.lyrics_empty")),
	}
	v.lyricsLbl.Wrapping = fyne.TextWrapWord

	v.shuffleBtn = widget.NewButtonWithIcon(i18n.T("gui.btn_shuffle"), theme.MediaReplayIcon(), vm.Shuffle)
	v.clearBtn = widget.NewButtonWithIcon(i18n.T("gui.btn_clear"), theme.DeleteIcon(), vm.Clear)

	v.list = widget.NewList(
		func() int { return len(v.state.Items) },
		func() fyne.CanvasObject {
			title := widget.NewLabel("Track")
			title.Truncation = fyne.TextTruncateEllipsis
			actBtn := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
			rmBtn := widget.NewButtonWithIcon("", theme.ContentRemoveIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(actBtn, rmBtn), title)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Items) {
				return
			}
			item := v.state.Items[idx]
			border := obj.(*fyne.Container)
			titleLbl := border.Objects[0].(*widget.Label)
			btns := border.Objects[1].(*fyne.Container)
			actBtn := btns.Objects[0].(*widget.Button)
			rmBtn := btns.Objects[1].(*widget.Button)

			prefix := ""
			if item.Active {
				prefix = "▶ "
			}
			label := prefix + item.Title
			if item.Artist != "" {
				label += " — " + item.Artist
			}
			if item.Marked {
				label += i18n.T("tui.room_insert_indicator")
			}
			titleLbl.SetText(label)

			rowIdx := idx
			if v.state.InRoom {
				actBtn.SetIcon(theme.ContentAddIcon())
			} else {
				actBtn.SetIcon(theme.MediaPlayIcon())
			}
			actBtn.OnTapped = func() { v.vm.PlayOrMarkItem(rowIdx) }

			if v.state.InRoom && (item.Active || !v.state.CanEdit) {
				rmBtn.Disable()
				rmBtn.OnTapped = nil
			} else {
				rmBtn.Enable()
				rmBtn.OnTapped = func() { v.vm.RemoveItem(rowIdx) }
			}
		},
	)
	v.list.OnSelected = func(id widget.ListItemID) {
		v.list.Unselect(id)
	}

	toolbar := container.NewHBox(v.shuffleBtn, v.clearBtn)
	queueBody := container.NewBorder(container.NewVBox(toolbar, v.emptyLbl, widget.NewSeparator()), nil, nil, nil, v.list)
	lyricsBody := container.NewVScroll(container.NewPadded(v.lyricsLbl))

	v.queueTab = container.NewTabItem(i18n.T("gui.side_queue"), queueBody)
	lyricsTab := container.NewTabItem(i18n.T("gui.side_lyrics"), lyricsBody)
	v.tabs = container.NewAppTabs(v.queueTab, lyricsTab)

	vm.Subscribe(func(st State) {
		v.state = st
		v.queueTab.Text = st.QueueTitle
		if st.CanEdit {
			v.shuffleBtn.Enable()
			v.clearBtn.Enable()
		} else {
			v.shuffleBtn.Disable()
			v.clearBtn.Disable()
		}
		if len(st.Items) == 0 {
			v.emptyLbl.Show()
		} else {
			v.emptyLbl.Hide()
		}
		v.lyricsLbl.SetText(st.Lyrics)
		v.list.Refresh()
		v.tabs.Refresh()
	})
	return v
}

// Tabs returns the AppTabs container for placement in the main window shell.
func (v *View) Tabs() *container.AppTabs { return v.tabs }
