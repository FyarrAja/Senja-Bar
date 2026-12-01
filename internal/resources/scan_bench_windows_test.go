//go:build windows

package resources

import "testing"

func BenchmarkProtectedSnapshot(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := ProtectedSnapshot(); err != nil {
			b.Fatal(err)
		}
	}
}
