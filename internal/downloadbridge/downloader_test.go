//go:build windows

package downloadbridge

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerDownloadsFileWithSafeNamingAndCollisionSuffix(t *testing.T) {
	payload := bytes.Repeat([]byte("senja-dl-test-"), 8192)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="installer:v1.zip"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	// Pre-create installer_v1.zip to verify collision suffixing.
	if err := os.WriteFile(filepath.Join(dir, "installer_v1.zip"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	var m Manager
	if err := m.StartToDir(srv.URL+"/download", dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := m.State()
		if st.Status == "done" {
			if st.FileName != "installer_v1 (1).zip" || st.Done != int64(len(payload)) {
				t.Fatalf("unexpected download state: %+v", st)
			}
			got, err := os.ReadFile(st.DestPath)
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(got))
			}
			return
		}
		if st.Status == "error" || st.Status == "cancelled" {
			t.Fatalf("download failed: %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("download timed out")
}

func TestManagerCancelCleansUpPartialFile(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10000000")
		_, _ = w.Write(make([]byte, 1024))
		fl, _ := w.(http.Flusher)
		if fl != nil {
			fl.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	dir := t.TempDir()
	var m Manager
	if err := m.StartToDir(srv.URL+"/big.iso", dir); err != nil {
		t.Fatal(err)
	}
	<-started
	if !m.Cancel() {
		t.Fatal("cancel returned false")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := m.State()
		if st.Status == "cancelled" {
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Fatalf("partial file left behind: %+v", entries)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("cancel timed out: %+v", m.State())
}
