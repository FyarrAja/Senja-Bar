//go:build windows

package downloadbridge

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const ReleaseURL = "https://github.com/anefzaoui/misterdownloadmanager/releases/latest"

var ErrNotInstalled = errors.New("Mister Download Manager belum terpasang; buka Unduh installer resmi")

const executable = "misterdownloadmanager.exe"

func validExecutable(path string) bool {
	path = strings.Trim(path, "\"")
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), executable) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func Find() (string, error) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			key, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+executable, registry.READ|view)
			if err == nil {
				path, _, _ := key.GetStringValue("")
				key.Close()
				if validExecutable(path) {
					return strings.Trim(path, "\""), nil
				}
			}
		}
	}
	for _, parent := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if parent == "" {
			continue
		}
		for _, folder := range []string{"Mister Download Manager", "MisterDownloadManager"} {
			path := filepath.Join(parent, folder, executable)
			if validExecutable(path) {
				return path, nil
			}
		}
	}
	if path, err := exec.LookPath(executable); err == nil {
		if absolute, err := filepath.Abs(path); err == nil && validExecutable(absolute) {
			return absolute, nil
		}
	}
	return "", ErrNotInstalled
}

func ValidLink(raw string) bool {
	if len(raw) == 0 || len(raw) > 8192 || strings.TrimSpace(raw) != raw {
		return false
	}
	for _, char := range raw {
		if char <= ' ' || char == 127 {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return false
	}
	return (parsed.Scheme == "https" || parsed.Scheme == "http") && strings.Contains(parsed.Hostname(), ".")
}

func Open() error { return launch() }

func AddURL(raw string) error {
	if !ValidLink(raw) {
		return fmt.Errorf("clipboard harus berisi satu URL http/https yang valid")
	}
	return launch("/d", raw)
}

func launch(args ...string) error {
	path, err := Find()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("MDM gagal dibuka: %w", err)
	}
	return cmd.Process.Release()
}
