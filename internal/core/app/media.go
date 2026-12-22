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

// MediaConfigFor returns the MPRIS bus name and identity for the given frontend.
func MediaConfigFor(frontend string) mpris.Config {
	switch frontend {
	case FrontendGUI:
		return mpris.Config{
			BusName:  "org.mpris.MediaPlayer2.kaset-gui",
			Identity: "Kaset GUI",
		}
	case "", FrontendTUI:
		return mpris.Config{
			BusName:  "org.mpris.MediaPlayer2.kaset",
			Identity: "kaset",
		}
	default:
		return mpris.Config{
			BusName:  frontend,
			Identity: frontend,
		}
	}
}

// RunMedia publishes state and forwards media key requests under this service's frontend MPRIS identity.
func (s *Service) RunMedia(ctx context.Context, state <-chan MediaState, action func(MediaAction)) error {
	return RunMediaWithConfig(ctx, MediaConfigFor(s.Frontend()), state, action)
}

// RunMediaWithConfig publishes state and forwards media key requests using an explicit MPRIS config.
func RunMediaWithConfig(ctx context.Context, cfg mpris.Config, state <-chan MediaState, action func(MediaAction)) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	server, err := mpris.Start(ctx, cfg, action)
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
