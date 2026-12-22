package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kaset-player/kaset/internal/cli"
	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/platform"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func main() {
	platform.ConfigureToolPath()
	i18n.Set("auto")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	service := app.New(youtube.New(youtube.ExecRunner{}))
	service.ApplyLanguage()
	code := cli.Execute(ctx, service)
	stop()
	os.Exit(code)
}
