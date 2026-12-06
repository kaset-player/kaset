// Package queue maintains playback order independently of a player.
package queue

import (
	"math/rand/v2"
	"slices"
)

// Repeat describes what happens at the end of a track.
type Repeat int

const (
	// RepeatOff stops at the end of the queue.
	RepeatOff Repeat = iota
	// RepeatOne repeats the current track.
	RepeatOne
	// RepeatAll wraps at the end of the queue.
	RepeatAll
)

// Queue stores insertion order separately from the active playback order.
type Queue[T any] struct {
	items   []T
	order   []int
	cursor  int
	shuffle bool
	repeat  Repeat
}

// Replace sets a new queue beginning at index.
func (q *Queue[T]) Replace(items []T, index int) {
	q.items = slices.Clone(items)
	q.order = make([]int, len(items))
	for i := range q.order {
		q.order[i] = i
	}
	q.cursor = max(0, min(index, len(items)-1))
	if q.shuffle && len(q.order) > 0 {
		q.randomize()
	}
}

// Append appends an item to the active order.
func (q *Queue[T]) Append(item T) {
	q.order = append(q.order, len(q.items))
	q.items = append(q.items, item)
}

// Current returns the current item, if present.
func (q Queue[T]) Current() (T, bool) {
	var zero T
	if len(q.order) == 0 {
		return zero, false
	}
	return q.items[q.order[q.cursor]], true
}

// Items returns a copy of the current playback order and its cursor.
func (q Queue[T]) Items() ([]T, int) {
	out := make([]T, 0, len(q.order))
	for _, i := range q.order {
		out = append(out, q.items[i])
	}
	return out, q.cursor
}

// Move advances the cursor if a track exists in the requested direction.
func (q *Queue[T]) Move(delta int, automatic bool) (T, bool) {
	var zero T
	if len(q.order) == 0 {
		return zero, false
	}
	if automatic && q.repeat == RepeatOne {
		return q.Current()
	}
	next := q.cursor + delta
	if q.repeat == RepeatAll {
		next = (next%len(q.order) + len(q.order)) % len(q.order)
	}
	if next < 0 || next >= len(q.order) {
		return zero, false
	}
	q.cursor = next
	return q.Current()
}

// ToggleShuffle changes playback order without interrupting the current track.
func (q *Queue[T]) ToggleShuffle() bool {
	q.shuffle = !q.shuffle
	if len(q.order) == 0 {
		return q.shuffle
	}
	if q.shuffle && len(q.order) > 0 {
		q.randomize()
	} else {
		q.cursor = q.order[q.cursor]
		slices.Sort(q.order)
	}
	return q.shuffle
}

func (q *Queue[T]) randomize() {
	others := make([]int, 0, len(q.order)-1)
	others = append(others, q.order[:q.cursor]...)
	others = append(others, q.order[q.cursor+1:]...)
	rand.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
	copy(q.order[:q.cursor], others[:q.cursor])
	copy(q.order[q.cursor+1:], others[q.cursor:])
}

// CycleRepeat advances through off, one and all.
func (q *Queue[T]) CycleRepeat() Repeat {
	q.repeat = (q.repeat + 1) % 3
	return q.repeat
}
