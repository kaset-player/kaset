package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

type audioPrefetch struct {
	id     string
	path   string
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

type roomAudioCache struct {
	dir      string
	active   *audioPrefetch
	ready    map[string]string
	finished map[string]bool
	fetch    func(context.Context, string, string) error
}

func newRoomAudioCache() *roomAudioCache {
	dir, err := config.NewRoomAudioCache()
	if err != nil {
		return nil
	}
	return &roomAudioCache{dir: dir, ready: make(map[string]string), finished: make(map[string]bool), fetch: fetchRoomAudio}
}

func (c *roomAudioCache) close() {
	if c == nil {
		return
	}
	if c.active != nil {
		c.active.cancel()
		<-c.active.done
	}
	_ = os.RemoveAll(c.dir)
}

func (c *roomAudioCache) sync(ctx context.Context, current, previous, next string) {
	if c == nil {
		return
	}
	keep := func(id string) bool { return id == current || id == previous || id == next }
	if c.active != nil {
		if !keep(c.active.id) {
			c.active.cancel()
		}
		select {
		case <-c.active.done:
			if c.active.err == nil {
				c.ready[c.active.id] = c.active.path
			}
			c.finished[c.active.id] = true
			c.active.cancel()
			c.active = nil
		default:
		}
	}
	for id := range c.finished {
		if !keep(id) {
			if path, ok := c.ready[id]; ok {
				_ = os.Remove(path)
				delete(c.ready, id)
			}
			delete(c.finished, id)
		}
	}
	if c.active != nil {
		return
	}
	for _, id := range [...]string{next, previous} {
		if id == current || c.finished[id] {
			continue
		}
		valid, err := youtube.VideoID(id)
		if err != nil || valid != id {
			continue
		}
		jobCtx, cancel := context.WithCancel(ctx)
		job := &audioPrefetch{id: id, path: filepath.Join(c.dir, id+".audio"), cancel: cancel, done: make(chan struct{})}
		c.active = job
		go func() {
			job.err = c.fetch(jobCtx, job.id, job.path)
			close(job.done)
		}()
		return
	}
}

func (c *roomAudioCache) path(id string) string {
	if c == nil {
		return ""
	}
	return c.ready[id]
}

func fetchRoomAudio(ctx context.Context, id, path string) error {
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	track, err := db.TrackByID(ctx, id)
	_ = db.Close()
	if err != nil && !errors.Is(err, library.ErrNotFound) {
		return err
	}
	if regularFile(track.Path) {
		return os.ErrExist
	}
	return youtube.PrefetchAudio(ctx, id, path)
}
