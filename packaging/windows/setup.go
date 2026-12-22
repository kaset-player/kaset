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
	"strings"
	"syscall"
	"unsafe"
)

//go:embed install.ps1 payload.exe
var payload embed.FS

var (
	release = "development"
	target  = "kaset"
)

func displayName() string {
	if target == "kaset-gui" {
		return "Kaset GUI"
	}
	return "Kaset"
}

func exeFilename() string {
	if target == "kaset-gui" {
		return "kaset-gui.exe"
	}
	return "kaset.exe"
}

func isTurkish() bool {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("GetUserDefaultLocaleName")
	if err := proc.Find(); err == nil {
		buf := make([]uint16, 85)
		r1, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if r1 > 0 {
			loc := strings.ToLower(syscall.UTF16ToString(buf[:r1]))
			return strings.HasPrefix(loc, "tr")
		}
	}
	return strings.HasPrefix(strings.ToLower(os.Getenv("LANG")), "tr")
}

func main() {
	tr := isTurkish()
	name := displayName()
	if err := install(context.Background(), tr); err != nil {
		if tr {
			fmt.Fprintln(os.Stderr, "Kurulum hatası:", err)
			fmt.Print("Kapatmak için Enter tuşuna bas.")
		} else {
			fmt.Fprintln(os.Stderr, "Installation error:", err)
			fmt.Print("Press Enter to close.")
		}
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
	if tr {
		fmt.Printf("Kurulum tamamlandı. Başlat menüsünden %s uygulamasını açabilirsin. Kapatmak için Enter tuşuna bas.", name)
	} else {
		fmt.Printf("Installation complete. You can open %s from the Start Menu. Press Enter to close.", name)
	}
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func install(ctx context.Context, tr bool) error {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		if tr {
			return fmt.Errorf("Windows sistem dizini bulunamadı")
		}
		return fmt.Errorf("Windows system directory not found")
	}
	stage, err := os.MkdirTemp("", "kaset-setup-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()

	scriptData, err := payload.ReadFile("install.ps1")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "install.ps1"), scriptData, 0o600); err != nil {
		return err
	}
	binData, err := payload.ReadFile("payload.exe")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, exeFilename()), binData, 0o600); err != nil {
		return err
	}

	powershell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", filepath.Join(stage, "install.ps1"), "-Version", release, "-Target", target)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
