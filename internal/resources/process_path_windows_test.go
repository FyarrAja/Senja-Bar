//go:build windows

package resources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestProcessPathHandlesShortAndFallbackBuffers(t *testing.T) {
	want, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1024, 1} {
		path, ok := queryProcessPath(windows.CurrentProcess(), make([]uint16, size))
		if !ok || !strings.EqualFold(filepath.Clean(path), filepath.Clean(want)) {
			t.Fatalf("buffer %d: path=%q ok=%v, want %q", size, path, ok, want)
		}
	}
}
