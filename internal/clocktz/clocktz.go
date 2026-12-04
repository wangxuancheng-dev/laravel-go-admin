package clocktz

import (
	"fmt"
	"strings"
	"time"
)

// Zone is a supported display/filter timezone.
type Zone string

const (
	UTC          Zone = "UTC"
	AsiaShanghai Zone = "Asia/Shanghai"
)

func Parse(name string) Zone {
	if name == string(AsiaShanghai) || name == "UTC+8" {
		return AsiaShanghai
	}
	return UTC
}

func offset(z Zone) time.Duration {
	if z == AsiaShanghai {
		return 8 * time.Hour
	}
	return 0
}

func location(z Zone) *time.Location {
	return time.FixedZone(string(z), int(offset(z)/time.Second))
}

type precision int

const (
	precisionDay precision = iota
	precisionMinute
	precisionSecond
)

// DayRange returns half-open [from, to) instants for a local calendar day YYYY-MM-DD.
func DayRange(z Zone, day string) (from, to time.Time, err error) {
	from, to, _, err = DateRange(z, day, day)
	return from, to, err
}

// DateRange returns half-open UTC bounds [from, to) for inclusive local from/to values.
// Each side may be a date (YYYY-MM-DD) or a datetime (YYYY-MM-DDTHH:MM[:SS] or with a space).
// Date-only ends include the whole day; minute/second ends include that unit.
// An empty side is unbounded (zero Time). Both empty returns bounded=false.
func DateRange(z Zone, fromRaw, toRaw string) (from, to time.Time, bounded bool, err error) {
	fromRaw = strings.TrimSpace(fromRaw)
	toRaw = strings.TrimSpace(toRaw)
	if fromRaw == "" && toRaw == "" {
		return time.Time{}, time.Time{}, false, nil
	}
	loc := location(z)
	if fromRaw != "" {
		start, _, err := parseLocal(fromRaw, loc)
		if err != nil {
			return time.Time{}, time.Time{}, false, err
		}
		from = start.UTC()
	}
	if toRaw != "" {
		end, prec, err := parseLocal(toRaw, loc)
		if err != nil {
			return time.Time{}, time.Time{}, false, err
		}
		to = exclusiveEnd(end, prec).UTC()
	}
	if !from.IsZero() && !to.IsZero() && !from.Before(to) {
		return time.Time{}, time.Time{}, false, fmt.Errorf("clocktz: from must be on or before to")
	}
	return from, to, true, nil
}

func parseLocal(raw string, loc *time.Location) (time.Time, precision, error) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), " ", "T")
	layouts := []struct {
		layout string
		prec   precision
	}{
		{"2006-01-02T15:04:05", precisionSecond},
		{"2006-01-02T15:04", precisionMinute},
		{"2006-01-02", precisionDay},
	}
	for _, item := range layouts {
		if t, err := time.ParseInLocation(item.layout, raw, loc); err == nil {
			return t, item.prec, nil
		}
	}
	return time.Time{}, 0, fmt.Errorf("clocktz: invalid datetime %q", raw)
}

func exclusiveEnd(t time.Time, prec precision) time.Time {
	switch prec {
	case precisionDay:
		return t.AddDate(0, 0, 1)
	case precisionMinute:
		return t.Add(time.Minute)
	default:
		return t.Add(time.Second)
	}
}
