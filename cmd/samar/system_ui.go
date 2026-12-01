//go:build windows

package main

import (
	"context"
	"samar/internal/systemtools"
	"time"
)

const wmSystemResult = wmApp + 80

type systemResult struct {
	snapshot *systemtools.Snapshot
}

// nativeSystem is telemetry shared by the RAM & CPU page. The former
// standalone System page and its maintenance/download actions were removed.
type nativeSystem struct {
	snapshot     systemtools.Snapshot
	loaded, busy bool
	results      chan systemResult
	lastRead     time.Time
}

func (n *nativeGlassPanel) readSystem() {
	s := &n.system
	if s.busy {
		return
	}
	s.busy = true
	s.results = make(chan systemResult, 1)
	ch, hwnd := s.results, n.hwnd
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		data := systemtools.Read(ctx)
		ch <- systemResult{snapshot: &data}
		postMessageW.Call(hwnd, wmSystemResult, 0, 0)
	}()
}

func (n *nativeGlassPanel) pollSystem() bool {
	s := &n.system
	select {
	case result := <-s.results:
		s.busy = false
		if result.snapshot != nil {
			s.snapshot = *result.snapshot
			s.loaded = true
			s.lastRead = time.Now()
		}
		return true
	default:
		return false
	}
}
