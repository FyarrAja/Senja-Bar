package resources

import (
	"sort"
	"strings"
)

const (
	MiB                = 1 << 20
	DefaultAutoTrimMiB = 400
	minTrimProcessRAM  = 16 * MiB
	minAutoTrimGrowth  = 128 * MiB
	trimBusyCPU        = 80
	maxAutoTrimBatch   = 6
	maxManualTrimBatch = 8
)

func windowIsBackground(pid, fgPID uint32, iconic bool) bool {
	return iconic || pid != fgPID
}

func trimPauseReason(foregroundPath string, fullscreen bool, cpu float64) string {
	switch {
	case fullscreen:
		return "aplikasi layar penuh sedang aktif"
	case foregroundPath == "":
		return "aplikasi aktif belum dapat diperiksa"
	case gameSensitive(foregroundPath):
		return "game sedang aktif di depan"
	case !(cpu >= 0 && cpu <= 100):
		return "beban CPU belum dapat diperiksa"
	case cpu >= trimBusyCPU:
		return "CPU sedang sibuk"
	default:
		return ""
	}
}

type systemCPUTimes struct{ idle, kernel, user uint64 }

func systemCPULoad(before, after systemCPUTimes) float64 {
	if after.idle < before.idle || after.kernel < before.kernel || after.user < before.user {
		return -1
	}
	idle := after.idle - before.idle
	total := (after.kernel - before.kernel) + (after.user - before.user)
	if total == 0 || idle > after.kernel-before.kernel {
		return -1
	}
	return 100 * float64(total-idle) / float64(total)
}

func (c Config) AutoTrimThresholdMiB() int {
	return DefaultAutoTrimMiB
}

func canTrim(p Candidate, c Config, audioOK, fullscreen bool) bool {
	return selected(c, p.Path) && audioOK && !fullscreen && p.Protected == "" && p.Minimized && !sensitive(p.Path)
}

// Compare against the reading before the last attempt. Refaulting the same
// pages must not trigger another automatic trim at every sample.
func trimRequested(p Candidate, c Config, manual bool, appRAM, lastAttempt uint64) bool {
	if manual {
		return true
	}
	return c.Automatic && appRAM >= uint64(c.AutoTrimThresholdMiB())*MiB && p.WorkingSet >= minTrimProcessRAM &&
		(lastAttempt == 0 || p.WorkingSet > lastAttempt && p.WorkingSet-lastAttempt >= max(minAutoTrimGrowth, lastAttempt/4))
}

func trimmableWorkingSets(all []Candidate, c Config, audioOK, fullscreen bool) map[string]uint64 {
	totals := make(map[string]uint64)
	for _, p := range all {
		if canTrim(p, c, audioOK, fullscreen) {
			totals[strings.ToLower(p.Path)] += p.WorkingSet
		}
	}
	return totals
}

func balancedTargets(all []Candidate, c Config, audioOK, fullscreen bool, lastAttempt func(Candidate) uint64) []uint32 {
	if !c.Automatic || !audioOK || fullscreen {
		return nil
	}
	totals := trimmableWorkingSets(all, c, audioOK, fullscreen)
	type scored struct {
		p      Candidate
		appRAM uint64
	}
	var candidates []scored
	for _, p := range all {
		appRAM := totals[strings.ToLower(p.Path)]
		if !canTrim(p, c, audioOK, fullscreen) || !trimRequested(p, c, false, appRAM, lastAttempt(p)) {
			continue
		}
		candidates = append(candidates, scored{p: p, appRAM: appRAM})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].appRAM != candidates[j].appRAM {
			return candidates[i].appRAM > candidates[j].appRAM
		}
		return betterTrimProcess(candidates[i].p, candidates[j].p)
	})
	limit := min(len(candidates), maxAutoTrimBatch)
	out := make([]uint32, limit)
	for i := 0; i < limit; i++ {
		out[i] = candidates[i].p.PID
	}
	return out
}

func balancedTarget(all []Candidate, c Config, audioOK, fullscreen bool, lastAttempt func(Candidate) uint64) uint32 {
	targets := balancedTargets(all, c, audioOK, fullscreen, lastAttempt)
	if len(targets) == 0 {
		return 0
	}
	return targets[0]
}

func manualTrimTargets(all []Candidate, c Config, audioOK, fullscreen bool, path string) []uint32 {
	var candidates []Candidate
	for _, p := range all {
		if (path == "" || strings.EqualFold(path, p.Path)) && p.WorkingSet > 0 && canTrim(p, c, audioOK, fullscreen) {
			candidates = append(candidates, p)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return betterTrimProcess(candidates[i], candidates[j])
	})
	limit := min(len(candidates), maxManualTrimBatch)
	out := make([]uint32, limit)
	for i := 0; i < limit; i++ {
		out[i] = candidates[i].PID
	}
	return out
}

func manualTrimTarget(all []Candidate, c Config, audioOK, fullscreen bool, path string) uint32 {
	targets := manualTrimTargets(all, c, audioOK, fullscreen, path)
	if len(targets) == 0 {
		return 0
	}
	return targets[0]
}

func betterTrimProcess(p, best Candidate) bool {
	return p.WorkingSet > best.WorkingSet || p.WorkingSet == best.WorkingSet && p.PID < best.PID
}