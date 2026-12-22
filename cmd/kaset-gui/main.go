package main

import (
	"context"
	"fmt"
	"os"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/platform"
	"github.com/kaset-player/kaset/internal/core/version"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func main() {
	platform.ConfigureToolPath()
	i18n.Set("auto")
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println(version.Number)
		return
	}
	service := app.NewForFrontend(youtube.New(youtube.ExecRunner{}), app.FrontendGUI)
	service.ApplyLanguage()
	app.CleanupOldBinary()

	guard, err := service.AcquireFrontendLock()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = guard.Close() }()

	if err := service.CheckDataDir(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--check-tools" {
		if err := app.CheckPlaybackTools(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Println("kaset-gui: not implemented yet")
}
