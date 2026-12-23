package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	coreapp "github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/platform"
	"github.com/kaset-player/kaset/internal/core/version"
	"github.com/kaset-player/kaset/internal/core/youtube"
	guiapp "github.com/kaset-player/kaset/internal/gui/app"
)

func main() {
	platform.ConfigureToolPath()
	i18n.Set("auto")
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println(version.Number)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	service := coreapp.NewForFrontend(youtube.New(youtube.ExecRunner{}), coreapp.FrontendGUI)
	code := guiapp.Run(ctx, service, os.Stderr)
	stop()
	os.Exit(code)
}
