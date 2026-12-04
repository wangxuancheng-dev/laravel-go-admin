package clocktz

import (
	"testing"
	"time"
)

func TestDateRangeInclusiveDays(t *testing.T) {
	from, to, bounded, err := DateRange(UTC, "2024-06-15", "2024-06-17")
	if err != nil {
		t.Fatal(err)
	}
	if !bounded {
		t.Fatal("expected bounded range")
	}
	wantFrom := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	wantTo := time.Date(2024, 6, 18, 0, 0, 0, 0, time.UTC)
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("got [%v, %v) want [%v, %v)", from, to, wantFrom, wantTo)
	}
}

func TestDateRangeDateTimeMinutes(t *testing.T) {
	from, to, bounded, err := DateRange(UTC, "2024-06-15T10:00", "2024-06-15T12:00")
	if err != nil {
		t.Fatal(err)
	}
	if !bounded {
		t.Fatal("expected bounded range")
	}
	wantFrom := time.Date(2024, 6, 15, 10, 0, 0, 0, time.UTC)
	wantTo := time.Date(2024, 6, 15, 12, 1, 0, 0, time.UTC) // inclusive through 12:00
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("got [%v, %v) want [%v, %v)", from, to, wantFrom, wantTo)
	}
}

func TestDateRangeDateTimeSeconds(t *testing.T) {
	from, to, bounded, err := DateRange(UTC, "2024-06-15 10:00:30", "2024-06-15 10:00:30")
	if err != nil {
		t.Fatal(err)
	}
	if !bounded {
		t.Fatal("expected bounded")
	}
	wantFrom := time.Date(2024, 6, 15, 10, 0, 30, 0, time.UTC)
	wantTo := time.Date(2024, 6, 15, 10, 0, 31, 0, time.UTC)
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("got [%v, %v) want [%v, %v)", from, to, wantFrom, wantTo)
	}
}

func TestDateRangeOpenEnded(t *testing.T) {
	from, to, bounded, err := DateRange(UTC, "2024-06-15T09:30", "")
	if err != nil {
		t.Fatal(err)
	}
	if !bounded || from.IsZero() || !to.IsZero() {
		t.Fatalf("got from=%v to=%v bounded=%v", from, to, bounded)
	}
}

func TestDateRangeEmpty(t *testing.T) {
	_, _, bounded, err := DateRange(UTC, "", "")
	if err != nil || bounded {
		t.Fatalf("bounded=%v err=%v", bounded, err)
	}
}

func TestDateRangeRejectsInverted(t *testing.T) {
	_, _, _, err := DateRange(UTC, "2024-06-18T12:00", "2024-06-15T12:00")
	if err == nil {
		t.Fatal("expected error for inverted range")
	}
}

func TestDateRangeShanghaiOffset(t *testing.T) {
	from, to, bounded, err := DateRange(AsiaShanghai, "2024-06-15T08:00", "2024-06-15T09:00")
	if err != nil {
		t.Fatal(err)
	}
	if !bounded {
		t.Fatal("expected bounded")
	}
	wantFrom := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	wantTo := time.Date(2024, 6, 15, 1, 1, 0, 0, time.UTC)
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("got [%v, %v) want [%v, %v)", from, to, wantFrom, wantTo)
	}
}
