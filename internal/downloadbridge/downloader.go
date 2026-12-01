//go:build windows

package downloadbridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type DownloadState struct {
	ID       uint64
	URL      string
	FileName string
	DestPath string
	Status   string // "idle", "downloading", "done", "error", "cancelled"
	Done     int64
	Total    int64
	Speed    float64
	Error    string
	Updated  time.Time
}

type Manager struct {
	mu     sync.Mutex
	nextID uint64
	state  DownloadState
	cancel context.CancelFunc
}

func Available() bool {
	_, err := Find()
	return err == nil
}

func DownloadsDir() string {
	if profile := os.Getenv("USERPROFILE"); profile != "" {
		return filepath.Join(profile, "Downloads")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Downloads")
	}
	return filepath.Join(os.TempDir(), "SenjaDownloads")
}

func OpenDownloadsFolder() error {
	dir := DownloadsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (m *Manager) State() DownloadState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *Manager) Start(rawURL string) error {
	return m.StartToDir(rawURL, DownloadsDir())
}

func (m *Manager) StartToDir(rawURL, dir string) error {
	rawURL = strings.TrimSpace(rawURL)
	if !ValidLink(rawURL) {
		return fmt.Errorf("clipboard harus berisi satu URL http/https yang valid")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("gagal menyiapkan folder unduhan: %w", err)
	}
	m.mu.Lock()
	if m.state.Status == "downloading" {
		m.mu.Unlock()
		return fmt.Errorf("unduhan lain sedang berjalan")
	}
	m.nextID++
	id := m.nextID
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	name := filenameFromURL(rawURL)
	m.state = DownloadState{
		ID:       id,
		URL:      rawURL,
		FileName: name,
		Status:   "downloading",
		Updated:  time.Now(),
	}
	m.mu.Unlock()

	go m.run(ctx, id, rawURL, dir, name)
	return nil
}

func (m *Manager) Cancel() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Status != "downloading" || m.cancel == nil {
		return false
	}
	m.cancel()
	return true
}

func (m *Manager) run(ctx context.Context, id uint64, rawURL, dir, fallbackName string) {
	client := &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		m.finishError(id, err)
		return
	}
	req.Header.Set("User-Agent", "Senja-Bar/1.0")
	resp, err := client.Do(req)
	if err != nil {
		m.finishError(id, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		m.finishError(id, fmt.Errorf("server mengembalikan HTTP %d", resp.StatusCode))
		return
	}
	name := resolveDownloadFilename(resp.Header.Get("Content-Disposition"), resp.Request.URL, fallbackName)
	destPath := uniqueDestPath(dir, name)
	partPath := fmt.Sprintf("%s.senja-%d.part", destPath, id)
	file, err := os.Create(partPath)
	if err != nil {
		m.finishError(id, err)
		return
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = file.Close()
			_ = os.Remove(partPath)
		}
	}()

	m.mu.Lock()
	if m.state.ID == id {
		m.state.FileName = filepath.Base(destPath)
		m.state.DestPath = destPath
		m.state.Total = resp.ContentLength
		m.state.Updated = time.Now()
	}
	m.mu.Unlock()

	buf := make([]byte, 64*1024)
	started := time.Now()
	lastSample := started
	var sampleBytes, done int64
	var speed float64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := file.Write(buf[:n]); writeErr != nil {
				m.finishError(id, writeErr)
				return
			}
			done += int64(n)
			sampleBytes += int64(n)
			now := time.Now()
			if dt := now.Sub(lastSample).Seconds(); dt >= 0.2 {
				inst := float64(sampleBytes) / dt
				if speed == 0 {
					speed = inst
				} else {
					speed = speed*0.6 + inst*0.4
				}
				lastSample = now
				sampleBytes = 0
				m.mu.Lock()
				if m.state.ID == id {
					m.state.Done = done
					m.state.Speed = speed
					m.state.Updated = now
				}
				m.mu.Unlock()
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			m.finishError(id, readErr)
			return
		}
	}
	if err := file.Close(); err != nil {
		m.finishError(id, err)
		return
	}
	if err := os.Rename(partPath, destPath); err != nil {
		m.finishError(id, err)
		return
	}
	cleanup = false
	elapsed := max(0.05, time.Since(started).Seconds())
	if speed == 0 && done > 0 {
		speed = float64(done) / elapsed
	}
	m.mu.Lock()
	if m.state.ID == id {
		m.state.Status = "done"
		m.state.Done = done
		if m.state.Total <= 0 {
			m.state.Total = done
		}
		m.state.Speed = speed
		m.state.Error = ""
		m.state.Updated = time.Now()
		m.cancel = nil
	}
	m.mu.Unlock()
}

func (m *Manager) finishError(id uint64, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.ID != id {
		return
	}
	m.cancel = nil
	m.state.Updated = time.Now()
	if errors.Is(err, context.Canceled) {
		m.state.Status = "cancelled"
		m.state.Error = "Unduhan dibatalkan"
		return
	}
	m.state.Status = "error"
	m.state.Error = err.Error()
}

func filenameFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "download.bin"
	}
	return sanitizeFilename(path.Base(parsed.Path))
}

func resolveDownloadFilename(disposition string, finalURL *url.URL, fallback string) string {
	if disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			if name := params["filename"]; name != "" {
				return sanitizeFilename(name)
			}
		}
	}
	if finalURL != nil {
		if base := path.Base(finalURL.Path); base != "" && base != "." && base != "/" {
			return sanitizeFilename(base)
		}
	}
	return sanitizeFilename(fallback)
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == "/" || name == ".." {
		return "download.bin"
	}
	clean := strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '_'
		default:
			if r < 32 {
				return -1
			}
			return r
		}
	}, name)
	clean = strings.Trim(clean, ". ")
	if clean == "" {
		return "download.bin"
	}
	return clean
}

func uniqueDestPath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
}
