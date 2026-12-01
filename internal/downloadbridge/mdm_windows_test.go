//go:build windows

package downloadbridge

import "testing"

func TestValidLinkRejectsUnsafeClipboardValues(t *testing.T) {
	for _, link := range []string{"https://example.com/file.zip?sig=abc", "http://downloads.example.org/a.iso"} {
		if !ValidLink(link) {
			t.Fatalf("valid download URL rejected: %q", link)
		}
	}
	for _, link := range []string{"", "file:///C:/secret", "javascript:alert(1)", "https://example.com/a\n/b", "https://user:pass@example.com/a", "https://example.com/a ", "https://localhost/a"} {
		if ValidLink(link) {
			t.Fatalf("unsafe clipboard URL accepted: %q", link)
		}
	}
}
