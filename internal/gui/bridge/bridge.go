// Package bridge marshals asynchronous core calls and event streams onto the Fyne UI thread.
package bridge

import (
	"context"
	"image"
	"sync"

	"fyne.io/fyne/v2"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/gui/assets"
)

// Bridge coordinates background core work and UI-thread updates without blocking rendering.
type Bridge struct {
	ctx      context.Context
	cancel   context.CancelFunc
	svc      *app.Service
	dispatch func(func())

	thumbMu      sync.Mutex
	thumbs       map[string]image.Image
	thumbPending map[string][]func(image.Image)
	thumbSem     chan struct{}
}

// New creates a Bridge bound to ctx and svc, dispatching UI updates through fyne.Do by default.
func New(ctx context.Context, svc *app.Service, dispatch func(func())) *Bridge {
	subCtx, cancel := context.WithCancel(ctx)
	if dispatch == nil {
		dispatch = fyne.Do
	}
	return &Bridge{
		ctx:          subCtx,
		cancel:       cancel,
		svc:          svc,
		dispatch:     dispatch,
		thumbs:       make(map[string]image.Image),
		thumbPending: make(map[string][]func(image.Image)),
		thumbSem:     make(chan struct{}, 4),
	}
}

// Context returns the lifecycle context managed by Bridge.
func (b *Bridge) Context() context.Context { return b.ctx }

// Service returns the underlying core application service.
func (b *Bridge) Service() *app.Service { return b.svc }

// Close cancels all background work subscribed to this bridge.
func (b *Bridge) Close() {
	if b != nil && b.cancel != nil {
		b.cancel()
	}
}

// UI schedules fn on the Fyne UI thread.
func (b *Bridge) UI(fn func()) {
	if b == nil || fn == nil {
		return
	}
	b.dispatch(fn)
}

// Go runs fn in a background goroutine with the bridge's lifecycle context.
func (b *Bridge) Go(fn func(context.Context)) {
	if b == nil || fn == nil {
		return
	}
	go func() {
		if b.ctx.Err() != nil {
			return
		}
		fn(b.ctx)
	}()
}

// Thumbnail returns a cached thumbnail immediately when available, or returns PlaceholderCover
// and loads the real image asynchronously, invoking onLoaded on the UI thread when ready.
func (b *Bridge) Thumbnail(id string, onLoaded func(image.Image)) image.Image {
	placeholder := assets.PlaceholderCover()
	if b == nil || b.svc == nil || id == "" {
		return placeholder
	}
	b.thumbMu.Lock()
	if img, ok := b.thumbs[id]; ok {
		b.thumbMu.Unlock()
		return img
	}
	if waiters, pending := b.thumbPending[id]; pending {
		if onLoaded != nil {
			b.thumbPending[id] = append(waiters, onLoaded)
		}
		b.thumbMu.Unlock()
		return placeholder
	}
	var list []func(image.Image)
	if onLoaded != nil {
		list = append(list, onLoaded)
	}
	b.thumbPending[id] = list
	b.thumbMu.Unlock()

	b.Go(func(ctx context.Context) {
		select {
		case b.thumbSem <- struct{}{}:
			defer func() { <-b.thumbSem }()
		case <-ctx.Done():
			return
		}
		img, err := b.svc.Thumbnail(ctx, id)
		b.thumbMu.Lock()
		waiters := b.thumbPending[id]
		delete(b.thumbPending, id)
		if err == nil && img != nil {
			if len(b.thumbs) >= 256 {
				clear(b.thumbs)
			}
			b.thumbs[id] = img
		}
		b.thumbMu.Unlock()
		if err != nil || img == nil {
			return
		}
		b.UI(func() {
			for _, cb := range waiters {
				cb(img)
			}
		})
	})
	return placeholder
}
