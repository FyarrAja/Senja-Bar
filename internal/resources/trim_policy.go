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

// adaptiveTrimConfig scales threshold & batch size by live system RAM pressure:
// low (<55%): light touch (600 MiB, batch 4); normal (55-74%): 400 MiB, batch 6;
// high (75-84%): proactive (200 MiB, batch 8); critical (>=85%): 150 MiB, batch 10.
func adaptiveTrimConfig(memPercent int) (thresholdMiB, batch int) {
	switch {
	case memPercent >= 85:
		return 150, 10
	case memPercent >= 75:
		return 200, 8
	case memPercent > 0 && memPercent < 55:
		return 600, 4
	default:
		return DefaultAutoTrimMiB, maxAutoTrimBatch
	}
}

func canTrim(p Candidate, c Config, audioOK, fullscreen bool) bool {
	return selected(c, p.Path) && audioOK && !fullscreen && p.Protected == "" && p.Minimized && !sensitive(p.Path)
}

// Compare against the reading before the last attempt. Refaulting the same
// pages must not trigger another automatic trim at every sample.
func trimRequested(p Candidate, c Config, manual bool, appRAM, lastAttempt uint64) bool {
	return trimRequestedSmart(p, c, manual, appRAM, lastAttempt, DefaultAutoTrimMiB, 0)
}

func trimRequestedSmart(p Candidate, c Config, manual bool, appRAM, lastAttempt uint64, thresholdMiB, strikes int) bool {
	if manual {
		return true
	}
	if !c.Automatic || appRAM < uint64(thresholdMiB)*MiB || p.WorkingSet < minTrimProcessRAM {
		return false
	}
	if lastAttempt == 0 {
		return true
	}
	shift := min(max(strikes, 0), 3)
	minGrowth := uint64(minAutoTrimGrowth) << shift
	return p.WorkingSet > lastAttempt && p.WorkingSet-lastAttempt >= max(minGrowth, lastAttempt/4)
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
	return balancedTargetsSmart(all, c, audioOK, fullscreen, 60, func(p Candidate) (uint64, int) {
		return lastAttempt(p), 0
	})
}

func balancedTargetsSmart(all []Candidate, c Config, audioOK, fullscreen bool, memPercent int, obs func(Candidate) (uint64, int)) []uint32 {
	if !c.Automatic || !audioOK || fullscreen {
		return nil
	}
	thresholdMiB, batch := adaptiveTrimConfig(memPercent)
	totals := trimmableWorkingSets(all, c, audioOK, fullscreen)
	type scored struct {
		p       Candidate
		appRAM  uint64
		strikes int
	}
	var candidates []scored
	for _, p := range all {
		appRAM := totals[strings.ToLower(p.Path)]
		last, strikes := obs(p)
		if !canTrim(p, c, audioOK, fullscreen) || !trimRequestedSmart(p, c, false, appRAM, last, thresholdMiB, strikes) {
			continue
		}
		candidates = append(candidates, scored{p: p, appRAM: appRAM, strikes: strikes})
	}
	sort.Slice(candidates, func(i, j int) bool {
		si := candidates[i].appRAM >> min(max(candidates[i].strikes, 0), 3)
		sj := candidates[j].appRAM >> min(max(candidates[j].strikes, 0), 3)
		if si != sj {
			return si > sj
		}
		return betterTrimProcess(candidates[i].p, candidates[j].p)
	})
	limit := min(len(candidates), batch)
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