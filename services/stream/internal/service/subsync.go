package service

import (
	"math"
	"sort"
)

var syncRatios = []float64{1, 25.0 / 23.976, 23.976 / 25.0, 24.0 / 23.976, 23.976 / 24.0, 25.0 / 24.0, 24.0 / 25.0}

const (
	syncBin       = 0.1
	syncMaxOffset = 120.0
	syncTolerance = 0.3
)

type syncModel struct {
	ratio   float64
	offset  float64
	matched int
	total   int
}

func (m syncModel) identity() bool {
	return m.ratio == 1 && math.Abs(m.offset) < 0.12
}

func (m syncModel) apply(cues []cue) []cue {
	out := make([]cue, 0, len(cues))
	for _, c := range cues {
		c.start = c.start*m.ratio + m.offset
		c.end = c.end*m.ratio + m.offset
		if c.end <= 0 {
			continue
		}
		if c.start < 0 {
			c.start = 0
		}
		out = append(out, c)
	}
	return out
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

func windowOffsets(ref, cand []float64) []float64 {
	hist := map[int]int{}
	var diffs []float64
	for _, a := range ref {
		lo := sort.SearchFloat64s(cand, a-syncMaxOffset)
		for i := lo; i < len(cand) && cand[i] <= a+syncMaxOffset; i++ {
			d := a - cand[i]
			diffs = append(diffs, d)
			hist[int(math.Floor(d/syncBin))]++
		}
	}
	type peak struct{ bin, count int }
	var peaks []peak
	for k, c := range hist {
		peaks = append(peaks, peak{k, c + hist[k-1] + hist[k+1]})
	}
	sort.Slice(peaks, func(i, j int) bool {
		if peaks[i].count != peaks[j].count {
			return peaks[i].count > peaks[j].count
		}
		return peaks[i].bin < peaks[j].bin
	})
	minCount := max(3, len(ref)/4)
	var out []float64
	for _, p := range peaks {
		if p.count < minCount || len(out) >= 3 {
			break
		}
		center := (float64(p.bin) + 0.5) * syncBin
		distinct := true
		for _, o := range out {
			if math.Abs(o-center) < 0.5 {
				distinct = false
			}
		}
		if !distinct {
			continue
		}
		var near []float64
		for _, d := range diffs {
			if math.Abs(d-center) <= 0.3 {
				near = append(near, d)
			}
		}
		if len(near) > 0 {
			out = append(out, median(near))
		}
	}
	return out
}

func nearestDiff(a float64, cand []float64, offset float64) (float64, bool) {
	i := sort.SearchFloat64s(cand, a-offset)
	best, found := 0.0, false
	for _, j := range []int{i - 1, i} {
		if j < 0 || j >= len(cand) {
			continue
		}
		d := a - cand[j]
		if math.Abs(d-offset) <= syncTolerance && (!found || math.Abs(d-offset) < math.Abs(best-offset)) {
			best, found = d, true
		}
	}
	return best, found
}

func countMatches(windows [][]float64, cand []float64, offset float64) (int, []float64) {
	n := 0
	var diffs []float64
	for _, w := range windows {
		for _, a := range w {
			if d, ok := nearestDiff(a, cand, offset); ok {
				n++
				diffs = append(diffs, d)
			}
		}
	}
	return n, diffs
}

func estimateSync(windows [][]float64, cand []cue) (syncModel, bool) {
	starts := make([]float64, len(cand))
	for i, c := range cand {
		starts[i] = c.start
	}
	sort.Float64s(starts)
	total := 0
	for _, w := range windows {
		total += len(w)
	}
	if total < 6 || len(starts) < 6 {
		return syncModel{}, false
	}

	var best syncModel
	found := false
	perRatio := map[float64]int{}
	for _, r := range syncRatios {
		mapped := make([]float64, len(starts))
		for i, s := range starts {
			mapped[i] = s * r
		}
		var offsets []float64
		for _, w := range windows {
			offsets = append(offsets, windowOffsets(w, mapped)...)
		}
		if len(offsets) == 0 {
			continue
		}
		for _, o := range offsets {
			if _, diffs := countMatches(windows, mapped, o); len(diffs) > 0 {
				o = median(diffs)
			}
			m, _ := countMatches(windows, mapped, o)
			perRatio[r] = max(perRatio[r], m)
			if !found || m > best.matched {
				best = syncModel{ratio: r, offset: o, matched: m, total: total}
				found = true
			}
		}
	}
	if !found || best.matched < max(6, int(0.5*float64(total))) {
		return syncModel{}, false
	}
	second := 0
	for r, m := range perRatio {
		if math.Abs(r-best.ratio) > 0.002 {
			second = max(second, m)
		}
	}
	if float64(best.matched) < 1.5*float64(second) {
		return syncModel{}, false
	}
	mapped := make([]float64, len(starts))
	for i, s := range starts {
		mapped[i] = s * best.ratio
	}
	good := 0
	for _, w := range windows {
		n, _ := countMatches([][]float64{w}, mapped, best.offset)
		if n >= max(3, int(0.4*float64(len(w)))) {
			good++
		}
	}
	if good < len(windows) {
		return syncModel{}, false
	}
	if len(windows) == 1 && best.matched < int(0.6*float64(total)) {
		return syncModel{}, false
	}
	return best, true
}
