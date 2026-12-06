//go:build windows && kaset_installer

package main

import (
	"bufio"
	"context"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed install.ps1 kaset.exe
var payload embed.FS

var release = "development"

func main() {
	if err := install(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "Kurulum hatası:", err)
		fmt.Print("Kapatmak için Enter tuşuna bas.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
	fmt.Print("Kurulum tamamlandı. Başlat menüsünden Kaset'i açabilirsin. Kapatmak için Enter tuşuna bas.")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func install(ctx context.Context) error {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return fmt.Errorf("Windows sistem dizini bulunamadı")
	}
	stage, err := os.MkdirTemp("", "kaset-setup-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	for _, name := range []string{"install.ps1", "kaset.exe"} {
		data, err := payload.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stage, name), data, 0o600); err != nil {
			return err
		}
	}
	powershell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", filepath.Join(stage, "install.ps1"), "-Version", release)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
