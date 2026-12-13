// Package daily builds per-day series for dashboard charts. Days are UTC
// calendar days, the same days API metering counts in.
package daily

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

// Point is one day's value; Day is YYYY-MM-DD.
type Point struct {
	Day   string `json:"day"`
	Value int64  `json:"value"`
}

// Days returns the last n UTC days, today last, each with value 0.
func Days(ctx context.Context, n int) []Point {
	n = max(n, 1)
	today := date.Now(ctx).UTC()
	out := make([]Point, n)
	for i := range n {
		out[i] = Point{Day: today.AddDate(0, 0, i-n+1).Format(time.DateOnly)}
	}
	return out
}

// Fill puts each day's value from values into the last n days, so days with
// nothing recorded still show as 0.
func Fill(ctx context.Context, n int, values map[string]int64) []Point {
	out := Days(ctx, n)
	for i := range out {
		out[i].Value = values[out[i].Day]
	}
	return out
}

// Created counts the rows of query made on each of the last n UTC days, by
// created_at. It reads only that column, so it suits tables the size of a
// workspace's users, not an event log.
func Created[T any](ctx context.Context, query *model.Builder[T], n int) ([]Point, error) {
	days := Days(ctx, n)
	since, err := time.Parse(time.DateOnly, days[0].Day)
	if err != nil {
		return nil, err
	}
	stamps, err := query.Where("created_at", ">=", since).Pluck[time.Time](ctx, "created_at")
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, n)
	for _, stamp := range stamps {
		counts[stamp.UTC().Format(time.DateOnly)]++
	}
	return Fill(ctx, n, counts), nil
}
