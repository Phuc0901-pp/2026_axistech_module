package api

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

// deriveHourlyRainfallReadings computes hourly rainfall totals (metric="rainfall_1h", unit="mm")
// bucketed by UTC hour from weather telemetry history without double-counting repeated polls.
// Priority: (1) direct rainfall/rainfall_1h not mirroring rainfall_last_24hrs,
// (2) positive deltas from cumulative rainfall_total,
// (3) positive step deltas from rolling rainfall_last_24hrs (gap <= 2h).
func deriveHourlyRainfallReadings(history []domain.TelemetryReading) []domain.TelemetryReading {
	if len(history) == 0 {
		return nil
	}

	type sample struct {
		minUnix int64
		ts      time.Time
		val     float64
	}
	directByMin := make(map[int64]sample)
	totalByMin := make(map[int64]sample)
	r24ByMin := make(map[int64]sample)
	allHours := make(map[int64]time.Time)

	var devID, extID, srcCode string
	for _, r := range history {
		if devID == "" {
			devID = r.DeviceID
			extID = r.ExternalID
			srcCode = r.SourceCode
		}
		if r.Value == nil || r.TimestampUTC.IsZero() {
			continue
		}
		val := *r.Value
		if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
			continue
		}
		ts := r.TimestampUTC.UTC()
		hr := ts.Truncate(time.Hour)
		allHours[hr.Unix()] = hr
		minKey := ts.Truncate(time.Minute).Unix()
		s := sample{minUnix: minKey, ts: ts, val: val}

		switch strings.ToLower(strings.TrimSpace(r.Metric)) {
		case "rainfall", "rainfall_1h":
			directByMin[minKey] = s
		case "rainfall_total":
			totalByMin[minKey] = s
		case "rainfall_last_24hrs", "rainfall_24h":
			r24ByMin[minKey] = s
		}
	}

	if len(directByMin) == 0 && len(totalByMin) == 0 && len(r24ByMin) == 0 {
		return nil
	}

	hourSums := make(map[int64]float64, len(allHours))
	for hrUnix := range allHours {
		hourSums[hrUnix] = 0
	}

	// Detect legacy rows where direct "rainfall" simply mirrored rolling "rainfall_last_24hrs".
	directMirrors24h := len(directByMin) > 0 && len(r24ByMin) > 0
	if directMirrors24h {
		for k, ds := range directByMin {
			if rs, ok := r24ByMin[k]; !ok || math.Abs(ds.val-rs.val) > 1e-6 {
				directMirrors24h = false
				break
			}
		}
	}

	sortedSamples := func(m map[int64]sample) []sample {
		list := make([]sample, 0, len(m))
		for _, s := range m {
			list = append(list, s)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ts.Before(list[j].ts) })
		return list
	}

	used := false
	if len(directByMin) > 0 && !directMirrors24h {
		for _, s := range sortedSamples(directByMin) {
			hrUnix := s.ts.Truncate(time.Hour).Unix()
			hourSums[hrUnix] += s.val
		}
		used = true
	}

	if !used && len(totalByMin) >= 2 {
		list := sortedSamples(totalByMin)
		for i := 1; i < len(list); i++ {
			delta := list[i].val - list[i-1].val
			if delta > 0 {
				hrUnix := list[i].ts.Truncate(time.Hour).Unix()
				hourSums[hrUnix] += delta
			}
		}
		used = true
	}

	if !used && len(r24ByMin) >= 1 {
		list := sortedSamples(r24ByMin)
		for i := 1; i < len(list); i++ {
			gap := list[i].ts.Sub(list[i-1].ts)
			if gap <= 0 || gap > 2*time.Hour {
				continue
			}
			delta := list[i].val - list[i-1].val
			if delta > 0 {
				hrUnix := list[i].ts.Truncate(time.Hour).Unix()
				hourSums[hrUnix] += delta
			}
		}
	}

	hrKeys := make([]int64, 0, len(hourSums))
	for k := range hourSums {
		hrKeys = append(hrKeys, k)
	}
	sort.Slice(hrKeys, func(i, j int) bool { return hrKeys[i] < hrKeys[j] })

	out := make([]domain.TelemetryReading, 0, len(hrKeys))
	for _, k := range hrKeys {
		v := math.Round(hourSums[k]*1000) / 1000
		out = append(out, domain.TelemetryReading{
			DeviceID:     devID,
			ExternalID:   extID,
			SourceCode:   srcCode,
			Metric:       "rainfall_1h",
			Value:        &v,
			Unit:         "mm",
			TimestampUTC: allHours[k],
		})
	}
	return out
}
