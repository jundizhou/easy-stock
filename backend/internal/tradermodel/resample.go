package tradermodel

import (
	"fmt"
	"slices"
	"time"

	"easy-stock/backend/internal/foundation"
)

// ResampledBar wraps a foundation.KLine with metadata indicating whether a synthetic bucket is partial.
type ResampledBar struct {
	Bar         foundation.KLine
	SourceCount int
	Partial     bool
}

// SortAndDedupeKLines returns a chronologically sorted copy of bars, keeping the last bar for duplicate timestamps.
func SortAndDedupeKLines(lines []foundation.KLine) []foundation.KLine {
	if len(lines) == 0 {
		return nil
	}
	copied := make([]foundation.KLine, 0, len(lines))
	for _, line := range lines {
		if line.Time.IsZero() || line.Close <= 0 || line.Open <= 0 || line.High <= 0 || line.Low <= 0 {
			continue
		}
		copied = append(copied, line)
	}
	if len(copied) == 0 {
		return nil
	}
	slices.SortStableFunc(copied, func(a, b foundation.KLine) int {
		return a.Time.Compare(b.Time)
	})
	deduped := make([]foundation.KLine, 0, len(copied))
	for _, line := range copied {
		if len(deduped) > 0 && deduped[len(deduped)-1].Time.Equal(line.Time) {
			deduped[len(deduped)-1] = line
			continue
		}
		deduped = append(deduped, line)
	}
	return deduped
}

// Resample3M aggregates 1-minute bars into session-aligned 3-minute candles (exact 80 bars/full trading day).
// Morning session: 09:31..11:30 (buckets 0..39, with 09:30 folded into bucket 0).
// Afternoon session: 13:01..15:00 (buckets 0..39).
func Resample3M(oneMin []foundation.KLine) []ResampledBar {
	sorted := SortAndDedupeKLines(oneMin)
	if len(sorted) == 0 {
		return nil
	}
	type bucketKey struct {
		day     string
		session int
		slot    int
	}
	var out []ResampledBar
	var curKey bucketKey
	hasCur := false

	for _, bar := range sorted {
		t := bar.Time.In(foundation.AStockLocation)
		mins := t.Hour()*60 + t.Minute()
		var session, slot int
		var endMin int
		switch {
		case mins < 12*60:
			session = 0
			offset := mins - (9*60 + 31)
			if offset < 0 {
				offset = 0
			}
			slot = offset / 3
			if slot > 39 {
				slot = 39
			}
			endMin = 9*60 + 30 + (slot+1)*3
		default:
			session = 1
			offset := mins - (13*60 + 1)
			if offset < 0 {
				offset = 0
			}
			slot = offset / 3
			if slot > 39 {
				slot = 39
			}
			endMin = 13*60 + (slot+1)*3
		}
		key := bucketKey{day: t.Format("2006-01-02"), session: session, slot: slot}
		bucketTime := time.Date(t.Year(), t.Month(), t.Day(), endMin/60, endMin%60, 0, 0, foundation.AStockLocation)
		if !hasCur || key != curKey {
			b := bar
			b.Time = bucketTime
			out = append(out, ResampledBar{Bar: b, SourceCount: 1})
			curKey = key
			hasCur = true
			continue
		}
		mergeBarInto(&out[len(out)-1], bar, bucketTime)
	}
	recomputeChangePct(out)
	if len(out) > 0 && out[len(out)-1].SourceCount < 3 {
		out[len(out)-1].Partial = true
	}
	return out
}

// Resample120M aggregates 60-minute bars into morning (<=11:30) and afternoon (>11:30) 120-minute candles.
func Resample120M(hourBars []foundation.KLine) []ResampledBar {
	sorted := SortAndDedupeKLines(hourBars)
	if len(sorted) == 0 {
		return nil
	}
	type bucketKey struct {
		day     string
		session int
	}
	var out []ResampledBar
	var curKey bucketKey
	hasCur := false

	for _, bar := range sorted {
		t := bar.Time.In(foundation.AStockLocation)
		mins := t.Hour()*60 + t.Minute()
		session := 1
		endHour, endMinute := 15, 0
		if mins <= 11*60+35 {
			session = 0
			endHour, endMinute = 11, 30
		}
		key := bucketKey{day: t.Format("2006-01-02"), session: session}
		bucketTime := time.Date(t.Year(), t.Month(), t.Day(), endHour, endMinute, 0, 0, foundation.AStockLocation)
		if !hasCur || key != curKey {
			b := bar
			b.Time = bucketTime
			out = append(out, ResampledBar{Bar: b, SourceCount: 1})
			curKey = key
			hasCur = true
			continue
		}
		mergeBarInto(&out[len(out)-1], bar, bucketTime)
	}
	recomputeChangePct(out)
	if len(out) > 0 && out[len(out)-1].SourceCount < 2 {
		out[len(out)-1].Partial = true
	}
	return out
}

// ResamplePairByYear aggregates consecutive pairs of bars (used for 2D from daily and 2W from weekly)
// resetting pair boundaries cleanly at each calendar year so historical pairing never shifts when new bars arrive.
func ResamplePairByYear(bars []foundation.KLine) []ResampledBar {
	sorted := SortAndDedupeKLines(bars)
	if len(sorted) == 0 {
		return nil
	}
	var out []ResampledBar
	currentYear := -1
	yearIndex := 0
	for _, bar := range sorted {
		t := bar.Time.In(foundation.AStockLocation)
		if t.Year() != currentYear {
			currentYear = t.Year()
			yearIndex = 0
		}
		if yearIndex%2 == 0 {
			out = append(out, ResampledBar{Bar: bar, SourceCount: 1})
		} else {
			mergeBarInto(&out[len(out)-1], bar, bar.Time)
		}
		yearIndex++
	}
	recomputeChangePct(out)
	if len(out) > 0 && out[len(out)-1].SourceCount < 2 {
		out[len(out)-1].Partial = true
	}
	return out
}

// ResampleMonthGroup aggregates monthly bars into fixed calendar groups (groupSize=2 for 双月, groupSize=3 for 季线).
func ResampleMonthGroup(monthBars []foundation.KLine, groupSize int) []ResampledBar {
	sorted := SortAndDedupeKLines(monthBars)
	if len(sorted) == 0 || groupSize <= 1 {
		return nil
	}
	var out []ResampledBar
	lastKey := ""
	for _, bar := range sorted {
		t := bar.Time.In(foundation.AStockLocation)
		slot := (int(t.Month()) - 1) / groupSize
		key := fmt.Sprintf("%04d-%d", t.Year(), slot)
		if key != lastKey {
			out = append(out, ResampledBar{Bar: bar, SourceCount: 1})
			lastKey = key
			continue
		}
		mergeBarInto(&out[len(out)-1], bar, bar.Time)
	}
	recomputeChangePct(out)
	if len(out) > 0 && out[len(out)-1].SourceCount < groupSize {
		out[len(out)-1].Partial = true
	}
	return out
}

func mergeBarInto(target *ResampledBar, next foundation.KLine, bucketTime time.Time) {
	if next.High > target.Bar.High {
		target.Bar.High = next.High
	}
	if next.Low < target.Bar.Low {
		target.Bar.Low = next.Low
	}
	target.Bar.Close = next.Close
	target.Bar.Volume += next.Volume
	target.Bar.Amount += next.Amount
	target.Bar.Time = bucketTime
	target.SourceCount++
}

func recomputeChangePct(items []ResampledBar) {
	for i := range items {
		if i == 0 {
			if items[i].Bar.PreviousClose > 0 {
				items[i].Bar.ChangePercent = (items[i].Bar.Close - items[i].Bar.PreviousClose) / items[i].Bar.PreviousClose * 100
			} else if items[i].Bar.Open > 0 {
				items[i].Bar.ChangePercent = (items[i].Bar.Close - items[i].Bar.Open) / items[i].Bar.Open * 100
			}
			continue
		}
		prevClose := items[i-1].Bar.Close
		if prevClose > 0 {
			items[i].Bar.PreviousClose = prevClose
			items[i].Bar.ChangePercent = (items[i].Bar.Close - prevClose) / prevClose * 100
		}
	}
}

// WrapNativeKLines wraps native bars into ResampledBar slices after sorting and deduplicating.
func WrapNativeKLines(lines []foundation.KLine) []ResampledBar {
	sorted := SortAndDedupeKLines(lines)
	out := make([]ResampledBar, len(sorted))
	for i, bar := range sorted {
		out[i] = ResampledBar{Bar: bar, SourceCount: 1}
	}
	return out
}
