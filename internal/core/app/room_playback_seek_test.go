package app

import (
	"testing"
	"time"
)

func TestRoomPlaybackDistinguishesLocalSeekFromRoomCorrection(t *testing.T) {
	now := time.Now()
	p := roomPlayback{lastRoomSeek: now.Add(-time.Second), roomSeekPosition: 25}
	for _, tc := range []struct {
		name     string
		position float64
		state    RoomState
		want     bool
	}{
		{"room correction in progress", 25.9, RoomState{Position: 27.1}, false},
		{"already aligned", 27.2, RoomState{Position: 27.1}, false},
		{"manual jump forward", 90, RoomState{Position: 27.1}, true},
		{"manual jump backward", 6, RoomState{Position: 27.1}, true},
		{"paused correction", 25, RoomState{Position: 26.5, Paused: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.isLocalSeek(tc.state, tc.position, now); got != tc.want {
				t.Fatalf("isLocalSeek() = %t, want %t", got, tc.want)
			}
		})
	}
}
