package ui

import (
	"fmt"
	"sort"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"

	"token-bucket-go/limiter"
)

// BucketRow is one formatted line of the metrics table.
type BucketRow struct {
	Key       string
	Available string
	Capacity  string
	Rate      string
	Total     string
	Allowed   string
	Rejected  string
	DropRate  string
}

// tableSummary aggregates counters over all buckets.
type tableSummary struct {
	Buckets  int
	Total    uint64
	Allowed  uint64
	Rejected uint64
}

var tableHeaders = []string{"Key ID", "Available", "Capacity", "Rate/s", "Total", "Allowed", "Rejected", "Drop %"}

func (r BucketRow) cells() []string {
	return []string{r.Key, r.Available, r.Capacity, r.Rate, r.Total, r.Allowed, r.Rejected, r.DropRate}
}

// snapshotMetrics returns the metrics of every bucket sorted by key.
func (s *UIState) snapshotMetrics() []limiter.BucketMetrics {
	metrics := s.getManager().GetAllMetrics()
	sort.Slice(metrics, func(i, j int) bool {
		return metrics[i].Key < metrics[j].Key
	})
	return metrics
}

// syncRowClicks keeps one Clickable per table row and copies the key of a
// clicked row into the key field.
func (s *UIState) syncRowClicks(gtx layout.Context, metrics []limiter.BucketMetrics) {
	if len(s.rowClicks) < len(metrics) {
		s.rowClicks = make([]widget.Clickable, len(metrics))
	}
	for i, m := range metrics {
		if s.rowClicks[i].Clicked(gtx) {
			s.keyEditor.SetText(m.Key)
		}
	}
}

// buildRows formats metrics for display and computes the totals.
func buildRows(metrics []limiter.BucketMetrics) ([]BucketRow, tableSummary) {
	sum := tableSummary{Buckets: len(metrics)}
	rows := make([]BucketRow, len(metrics))

	for i, m := range metrics {
		sum.Total += m.TotalRequests
		sum.Allowed += m.AllowedRequests
		sum.Rejected += m.RejectedRequests

		drop := 0.0
		if m.TotalRequests > 0 {
			drop = float64(m.RejectedRequests) / float64(m.TotalRequests) * 100.0
		}
		rows[i] = BucketRow{
			Key:       m.Key,
			Available: fmt.Sprintf("%.2f", m.CurrentTokens),
			Capacity:  fmt.Sprintf("%.1f", m.Capacity),
			Rate:      fmt.Sprintf("%.1f/s", m.RefillRate),
			Total:     strconv.FormatUint(m.TotalRequests, 10),
			Allowed:   strconv.FormatUint(m.AllowedRequests, 10),
			Rejected:  strconv.FormatUint(m.RejectedRequests, 10),
			DropRate:  fmt.Sprintf("%.1f%%", drop),
		}
	}
	return rows, sum
}
