package clocktz

import (
	"fmt"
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

// DayRange returns half-open [from, to) instants for a local calendar day YYYY-MM-DD.
func DayRange(z Zone, day string) (from, to time.Time, err error) {
	start, err := time.ParseInLocation("2006-01-02", day, time.FixedZone(string(z), int(offset(z)/time.Second)))
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("clocktz: invalid day %q", day)
	}
	return start.UTC(), start.AddDate(0, 0, 1).UTC(), nil
}
