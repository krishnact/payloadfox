package metering

import (
	"testing"
	"time"
)

func TestMonthBucket(t *testing.T) {
	start, end := MonthBounds(time.Date(2026, 2, 15, 10, 30, 0, 0, time.FixedZone("WIB", 7*3600)))
	if start.Day() != 1 || start.Month() != time.February || start.Location() != time.UTC {
		t.Fatalf("month start: %v", start)
	}
	if !end.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("month end: %v", end)
	}
	s2, _ := MonthBounds(time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC))
	e2, _ := MonthBounds(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if !s2.Equal(e2) {
		t.Errorf("same month must share bucket: %v %v", s2, e2)
	}
	y, m, d := start.Date()
	ye, me, de := end.Add(-time.Second).Date()
	if y != 2026 || m != time.February || d != 1 || ye != 2026 || me != time.February || de != 28 {
		t.Errorf("feb 2026 window: %v..%v", start, end)
	}
}

func TestDayBucket(t *testing.T) {
	start, end := DayBucket(time.Date(2026, 11, 11, 15, 4, 5, 0, time.FixedZone("WIB", 7*3600)))
	if !end.After(start) || end.Sub(start) != 24*time.Hour {
		t.Fatalf("window: %v %v", start, end)
	}
	if start.Hour() != 0 || start.Location() != time.UTC {
		t.Errorf("bucket must be a UTC day: %v", start)
	}
	// Same UTC day, different local times -> same bucket.
	a, _ := DayBucket(time.Date(2026, 11, 11, 23, 59, 59, 0, time.UTC))
	b, _ := DayBucket(time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC))
	if !a.Equal(b) {
		t.Errorf("same day split: %v %v", a, b)
	}
}
