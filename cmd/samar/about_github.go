//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"sync"
	"time"
	"unsafe"
)

type githubProfile struct {
	Name        string `json:"name"`
	Login       string `json:"login"`
	AvatarURL   string `json:"avatar_url"`
	Followers   int    `json:"followers"`
	PublicRepos int    `json:"public_repos"`
	Stars       int
	Loaded      bool
}

var (
	ghMu        sync.Mutex
	ghProfile   = githubProfile{Name: "Akhyar", Login: "FyarrAja"}
	ghStarted   bool
	ghAvatarBmp uintptr
	ghAvatarPix []byte
)

func githubProfileSnapshot() (githubProfile, uintptr) {
	ghMu.Lock()
	p := ghProfile
	bmp := ghAvatarBmp
	ghMu.Unlock()
	return p, bmp
}

func ensureGithubProfileLoaded(hwnd uintptr) {
	ghMu.Lock()
	if ghStarted {
		ghMu.Unlock()
		return
	}
	ghStarted = true
	ghMu.Unlock()

	go func() {
		client := &http.Client{Timeout: 8 * time.Second}
		fetchJSON := func(u string, dst any) bool {
			req, err := http.NewRequest(http.MethodGet, u, nil)
			if err != nil {
				return false
			}
			req.Header.Set("User-Agent", "SenjaBar/1.3")
			resp, err := client.Do(req)
			if err != nil {
				return false
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return false
			}
			return json.NewDecoder(resp.Body).Decode(dst) == nil
		}

		var user githubProfile
		if fetchJSON("https://api.github.com/users/FyarrAja", &user) {
			if user.Name == "" {
				user.Name = user.Login
			}
			var repo struct {
				Stars int `json:"stargazers_count"`
			}
			if fetchJSON("https://api.github.com/repos/"+githubRepository, &repo) {
				user.Stars = repo.Stars
			}
			user.Loaded = true
			ghMu.Lock()
			ghProfile = user
			ghMu.Unlock()
			if hwnd != 0 {
				postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
			}

			if user.AvatarURL != "" {
				avURL := user.AvatarURL
				if req, err := http.NewRequest(http.MethodGet, avURL+"&s=128", nil); err == nil {
					req.Header.Set("User-Agent", "SenjaBar/1.3")
					if resp, err := client.Do(req); err == nil {
						data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
						_ = resp.Body.Close()
						if src, _, err := image.Decode(bytes.NewReader(data)); err == nil {
							const sz = 64
							sb := src.Bounds()
							sw, sh := sb.Dx(), sb.Dy()
							if sw > 0 && sh > 0 {
								pix := make([]byte, sz*sz*4)
								for y := 0; y < sz; y++ {
									sy := sb.Min.Y + y*sh/sz
									for x := 0; x < sz; x++ {
										sx := sb.Min.X + x*sw/sz
										r, g, b, _ := src.At(sx, sy).RGBA()
										i := (y*sz + x) * 4
										pix[i] = byte(b >> 8)
										pix[i+1] = byte(g >> 8)
										pix[i+2] = byte(r >> 8)
										pix[i+3] = 255
									}
								}
								var bmp uintptr
								nativeG("GdipCreateBitmapFromScan0", sz, sz, sz*4, 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bmp)))
								ghMu.Lock()
								ghAvatarBmp = bmp
								ghAvatarPix = pix
								ghMu.Unlock()
								if hwnd != 0 {
									postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
								}
							}
						}
					}
				}
			}
		}
	}()
}

func githubProfileSubtitle(p githubProfile) string {
	if !p.Loaded {
		return "@" + p.Login + "  ·  github.com/" + githubRepository
	}
	return fmt.Sprintf("@%s  ·  %d followers  ·  %d repo", p.Login, p.Followers, p.PublicRepos)
}
