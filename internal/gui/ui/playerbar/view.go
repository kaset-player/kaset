package playerbar

import (
	"image"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/gui/assets"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

type tipIconButton struct {
	widget.Button
	tip    string
	onHint func(string)
}

func newTipIconButton(icon fyne.Resource, tip string, onHint func(string), tapped func()) *tipIconButton {
	b := &tipIconButton{tip: tip, onHint: onHint}
	b.ExtendBaseWidget(b)
	b.SetIcon(icon)
	b.OnTapped = tapped
	return b
}

func (b *tipIconButton) MouseIn(*desktop.MouseEvent) {
	if b.onHint != nil {
		b.onHint(b.tip)
	}
}

func (b *tipIconButton) MouseMoved(*desktop.MouseEvent) {}

func (b *tipIconButton) MouseOut() {
	if b.onHint != nil {
		b.onHint("")
	}
}

// View renders the persistent bottom player bar bound to a ViewModel.
type View struct {
	vm         *ViewModel
	br         *bridge.Bridge
	root       fyne.CanvasObject
	cover      *canvas.Image
	lastThumb  string
	titleLbl   *widget.Label
	subLbl     *widget.Label
	prevBtn    *tipIconButton
	playBtn    *tipIconButton
	nextBtn    *tipIconButton
	shuffleBtn *tipIconButton
	repeatBtn  *tipIconButton
	videoBtn   *tipIconButton
	sideBtn    *tipIconButton
	elapsed    *widget.Label
	total      *widget.Label
	seekBar    *widget.Slider
	volBar     *widget.Slider
	syncing    bool
}

// NewView constructs the bottom player bar widget hierarchy.
func NewView(vm *ViewModel, br *bridge.Bridge, onHint func(string)) *View {
	v := &View{
		vm:       vm,
		br:       br,
		cover:    canvas.NewImageFromImage(assets.PlaceholderCover()),
		titleLbl: widget.NewLabelWithStyle(i18n.T("gui.player_nothing"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		subLbl:   widget.NewLabel(""),
		elapsed:  widget.NewLabel("0:00"),
		total:    widget.NewLabel("0:00"),
		seekBar:  widget.NewSlider(0, 1000),
		volBar:   widget.NewSlider(0, 100),
	}
	v.cover.FillMode = canvas.ImageFillContain
	v.cover.SetMinSize(fyne.NewSquareSize(48))
	v.titleLbl.Truncation = fyne.TextTruncateEllipsis
	v.subLbl.Truncation = fyne.TextTruncateEllipsis

	v.prevBtn = newTipIconButton(theme.MediaSkipPreviousIcon(), i18n.T("gui.player_prev_tip"), onHint, vm.TriggerPrev)
	v.playBtn = newTipIconButton(theme.MediaPlayIcon(), i18n.T("gui.player_play_tip"), onHint, vm.TriggerPlayPause)
	v.nextBtn = newTipIconButton(theme.MediaSkipNextIcon(), i18n.T("gui.player_next_tip"), onHint, vm.TriggerNext)
	v.shuffleBtn = newTipIconButton(theme.MediaReplayIcon(), i18n.T("gui.player_shuffle_tip"), onHint, vm.TriggerToggleShuffle)
	v.repeatBtn = newTipIconButton(theme.ViewRefreshIcon(), i18n.T("gui.player_repeat_tip"), onHint, vm.TriggerCycleRepeat)
	v.videoBtn = newTipIconButton(theme.MediaVideoIcon(), i18n.T("gui.player_video_tip"), onHint, vm.TriggerToggleVideo)
	v.sideBtn = newTipIconButton(theme.ListIcon(), i18n.T("gui.side_toggle_tip"), onHint, vm.TriggerToggleSide)

	v.seekBar.Step = 1
	v.seekBar.OnChangeEnded = func(val float64) {
		if !v.syncing {
			vm.TriggerSeekRatio(val)
		}
	}
	v.volBar.Step = 1
	v.volBar.Value = 70
	v.volBar.OnChanged = func(val float64) {
		if !v.syncing {
			vm.TriggerVolume(int(math.Round(val)))
		}
	}

	metaCol := container.NewVBox(v.titleLbl, v.subLbl)
	left := container.NewBorder(nil, nil, container.NewPadded(v.cover), nil, metaCol)
	transport := container.NewHBox(v.prevBtn, v.playBtn, v.nextBtn, v.shuffleBtn, v.repeatBtn, v.videoBtn)
	seekRow := container.NewBorder(nil, nil, v.elapsed, v.total, v.seekBar)
	center := container.NewBorder(nil, nil, transport, nil, seekRow)

	volBox := container.NewBorder(nil, nil, widget.NewIcon(theme.VolumeUpIcon()), nil, container.NewGridWrap(fyne.NewSize(96, 36), v.volBar))
	right := container.NewHBox(volBox, v.sideBtn)

	bar := container.NewGridWithColumns(3, left, center, container.NewBorder(nil, nil, nil, right))
	v.root = container.NewVBox(widget.NewSeparator(), container.NewPadded(bar))

	vm.Subscribe(v.applyState)
	return v
}

// Object returns the root CanvasObject for embedding into the main window layout.
func (v *View) Object() fyne.CanvasObject { return v.root }

func (v *View) applyState(st State) {
	v.syncing = true
	defer func() { v.syncing = false }()

	v.titleLbl.SetText(st.DisplayTitle())
	v.subLbl.SetText(st.RoomBadge())

	if st.Playing && !st.Paused {
		v.playBtn.SetIcon(theme.MediaPauseIcon())
	} else {
		v.playBtn.SetIcon(theme.MediaPlayIcon())
	}
	if st.Shuffled {
		v.shuffleBtn.Importance = widget.HighImportance
	} else {
		v.shuffleBtn.Importance = widget.MediumImportance
	}
	v.shuffleBtn.Refresh()

	switch st.RepeatMode {
	case 1:
		v.repeatBtn.SetText("1")
		v.repeatBtn.tip = i18n.T("gui.player_repeat_one")
		v.repeatBtn.Importance = widget.HighImportance
	case 2:
		v.repeatBtn.SetText("∞")
		v.repeatBtn.tip = i18n.T("gui.player_repeat_all")
		v.repeatBtn.Importance = widget.HighImportance
	default:
		v.repeatBtn.SetText("")
		v.repeatBtn.tip = i18n.T("gui.player_repeat_off")
		v.repeatBtn.Importance = widget.MediumImportance
	}
	v.repeatBtn.Refresh()

	if st.ShowVideo {
		v.videoBtn.Importance = widget.HighImportance
	} else {
		v.videoBtn.Importance = widget.MediumImportance
	}
	v.videoBtn.Refresh()

	if st.SideOpen {
		v.sideBtn.Importance = widget.HighImportance
	} else {
		v.sideBtn.Importance = widget.MediumImportance
	}
	v.sideBtn.Refresh()

	setEnabled(v.playBtn, st.CanPlay)
	setEnabled(v.prevBtn, st.CanPrev)
	setEnabled(v.nextBtn, st.CanNext)
	setEnabled(v.shuffleBtn, !st.InRoom)
	setEnabled(v.repeatBtn, !st.InRoom)
	if st.CanSeek && st.Duration > 0 {
		v.seekBar.Enable()
	} else {
		v.seekBar.Disable()
	}

	v.elapsed.SetText(FormatClock(st.Position))
	v.total.SetText(FormatClock(st.Duration))
	v.seekBar.SetValue(st.ProgressRatio())
	v.volBar.SetValue(float64(st.Volume))

	if st.TrackID != v.lastThumb {
		v.lastThumb = st.TrackID
		if st.TrackID == "" || v.br == nil {
			v.setCoverImage(assets.PlaceholderCover())
		} else {
			id := st.TrackID
			img := v.br.Thumbnail(id, func(loaded image.Image) {
				if v.lastThumb == id {
					v.setCoverImage(loaded)
				}
			})
			v.setCoverImage(img)
		}
	}
}

func (v *View) setCoverImage(img image.Image) {
	v.cover.Image = img
	v.cover.Refresh()
}

func setEnabled(btn *tipIconButton, enabled bool) {
	if enabled {
		btn.Enable()
	} else {
		btn.Disable()
	}
}
