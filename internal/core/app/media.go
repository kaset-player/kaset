package app

import (
	"context"
	"runtime"

	"github.com/kaset-player/kaset/internal/core/mpris"
)

// MediaState is the public state sent to desktop media controllers.
type MediaState = mpris.State

// MediaAction is an action requested by a desktop media controller.
type MediaAction = mpris.Action

// RunMedia publishes state and forwards media key requests until ctx ends.
func RunMedia(ctx context.Context, state <-chan MediaState, action func(MediaAction)) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	server, err := mpris.Start(ctx, action)
	if err != nil || server == nil {
		return err
	}
	defer func() { _ = server.Close() }()
	for {
		select {
		case <-ctx.Done():
			return nil
		case current, ok := <-state:
			if !ok {
				return nil
			}
			server.Update(current)
		}
	}
}
