package queue

import (
	"slices"
	"testing"
)

func TestShufflePreservesCurrentAndRepeat(t *testing.T) {
	var q Queue[int]
	q.ToggleShuffle()
	q.Replace(nil, 0)
	q.ToggleShuffle()
	q.Replace([]int{1, 2, 3, 4}, 2)
	q.ToggleShuffle()
	order, cursor := q.Items()
	if cursor != 2 || order[cursor] != 3 {
		t.Fatalf("shuffle moved current track: %v at %d", order, cursor)
	}
	q.ToggleShuffle()
	order, cursor = q.Items()
	if cursor != 2 || !slices.Equal(order, []int{1, 2, 3, 4}) {
		t.Fatalf("insertion order not restored: %v at %d", order, cursor)
	}
	q.CycleRepeat()
	if got, ok := q.Move(1, true); !ok || got != 3 {
		t.Fatalf("repeat one: %d, %t", got, ok)
	}
	q.CycleRepeat()
	if got, ok := q.Move(2, true); !ok || got != 1 {
		t.Fatalf("repeat all: %d, %t", got, ok)
	}
}
