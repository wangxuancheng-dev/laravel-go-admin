package clocktz

import (
	"context"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // hosts without a zoneinfo database (Windows, slim images)

	"go.laravel.com/lang"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Zone is a supported display/filter timezone, named by its IANA name.
type Zone string

const (
	UTC          Zone = "UTC"
	AsiaShanghai Zone = "Asia/Shanghai"
)

// Supported lists the zones users can pick. timezoneCatalog in
// resources/js/lib/timezone.ts lists the same names (tests/lint checks it).
var Supported = []Zone{UTC, AsiaShanghai}

var locations = loadLocations()

func loadLocations() map[Zone]*time.Location {
	out := make(map[Zone]*time.Location, len(Supported))
	for _, z := range Supported {
		loc, err := time.LoadLocation(string(z))
		if err != nil {
			panic(fmt.Sprintf("clocktz: load %s: %v", z, err))
		}
		out[z] = loc
	}
	return out
}

// Names returns the supported zone names, for rule.In and the like.
func Names() []string {
	out := make([]string, len(Supported))
	for i, z := range Supported {
		out[i] = string(z)
	}
	return out
}

// Lookup resolves a supported zone name; empty means UTC.
func Lookup(name string) (Zone, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return UTC, true
	}
	z := Zone(name)
	_, ok := locations[z]
	return z, ok
}

// Parse resolves name like Lookup, but treats an unknown zone as UTC: list
// filters drop bad query values the same way. Forms check names with Valid.
func Parse(name string) Zone {
	if z, ok := Lookup(name); ok {
		return z
	}
	return UTC
}

// Valid rejects zone names outside Supported; empty passes and means UTC.
var Valid = rule.Func(func(ctx context.Context, field validation.Field) error {
	if _, ok := Lookup(field.String()); !ok {
		return field.Fail(lang.Get(ctx, "Choose a supported timezone."))
	}
	return nil
})

func location(z Zone) *time.Location {
	if loc, ok := locations[z]; ok {
		return loc
	}
	return time.UTC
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

// Location is z's time zone rules, for wall-clock checks such as business
// hours.
func (z Zone) Location() *time.Location { return location(z) }
