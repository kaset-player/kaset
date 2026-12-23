package playerbar

import (
	"context"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/player"
)

func TestViewModelBoundToFakePlayerAndRoomPermissions(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	fake := player.NewFake(player.Options{Volume: 70, Paused: true})
	_ = fake.Load(context.Background(), "/tmp/song.opus")

	vm := NewViewModel(Actions{
		OnPlayPause: func() {
			st := fake.State()
			_ = fake.SetPaused(context.Background(), !st.Paused)
		},
		OnSeek: func(sec float64) {
			_ = fake.SeekTo(context.Background(), sec)
		},
		OnVolume: func(vol int) {
			_ = fake.SetVolume(context.Background(), vol)
		},
	})

	vm.Update(State{
		TrackID:  "dQw4w9WgXcQ",
		Title:    "Sample Song",
		Artist:   "Kaset Artist",
		Playing:  true,
		Paused:   fake.State().Paused,
		Position: 30,
		Duration: 120,
		Volume:   fake.State().Volume,
		CanPlay:  true,
		CanSeek:  true,
	})

	if got := vm.State().DisplayTitle(); got != "Sample Song — Kaset Artist" {
		t.Fatalf("DisplayTitle = %q", got)
	}
	if got := FormatClock(125); got != "2:05" {
		t.Fatalf("FormatClock(125) = %q, want 2:05", got)
	}

	vm.TriggerPlayPause()
	if fake.State().Paused {
		t.Fatal("expected TriggerPlayPause to unpause FakePlayer")
	}
	vm.TriggerSeekRatio(500) // 50% of 120s = 60s
	if fake.State().Position != 60 {
		t.Fatalf("expected FakePlayer seek to 60s, got %v", fake.State().Position)
	}
	vm.TriggerVolume(45)
	if fake.State().Volume != 45 {
		t.Fatalf("expected FakePlayer volume 45, got %d", fake.State().Volume)
	}

	// Guest in a host-controlled room: play/seek blocked, local volume still works.
	vm.Update(State{
		Title:    "Room Song",
		InRoom:   true,
		RoomName: "Chill Room",
		Duration: 200,
		CanPlay:  false,
		CanSeek:  false,
	})
	vm.TriggerSeekRatio(900)
	if fake.State().Position != 60 {
		t.Fatal("guest without CanSeek must not trigger seek")
	}
	if badge := vm.State().RoomBadge(); badge != "Room: Chill Room" {
		t.Fatalf("unexpected RoomBadge: %q", badge)
	}
}

func TestPlayerBarViewWidgetRendersAndDisablesWithoutPermission(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	toggled := false
	vm := NewViewModel(Actions{
		OnPlayPause: func() { toggled = true },
	})
	view := NewView(vm, nil, nil)
	w := test.NewWindow(view.Object())
	defer w.Close()

	// Disabled when CanPlay == false.
	vm.Update(State{Title: "Locked", CanPlay: false})
	if !view.playBtn.Disabled() {
		t.Fatal("expected play button disabled when CanPlay is false")
	}
	test.Tap(view.playBtn)
	if toggled {
		t.Fatal("disabled play button should not fire OnPlayPause")
	}

	// Enabled when CanPlay == true.
	vm.Update(State{Title: "Unlocked", CanPlay: true})
	if view.playBtn.Disabled() {
		t.Fatal("expected play button enabled when CanPlay is true")
	}
	test.Tap(view.playBtn)
	if !toggled {
		t.Fatal("enabled play button did not fire OnPlayPause")
	}
}
