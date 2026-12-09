package read_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

var now = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func validRead() read.Read {
	return read.Read{
		Plate:      "AB12C",
		Timestamp:  now.Add(-time.Minute),
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.10,
		Confidence: 0.9,
	}
}

// problemsOf returns the problems of a validation error, nil for a nil error,
// and fails the test for any other error.
func problemsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	if !errors.Is(err, read.ErrInvalidRead) {
		t.Fatalf("errors.Is(err, ErrInvalidRead) = false for %v", err)
	}
	var ve *read.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("errors.As(err, *ValidationError) = false for %v", err)
	}
	return ve.Problems
}

func TestReadValidate(t *testing.T) {
	const (
		plateLength  = "plate: must be 2-10 characters"
		plateChars   = "plate: must contain only A-Z and 0-9"
		tooLate      = "timestamp: must be at most 5 minutes in the future"
		cameraTooBig = "camera_id: must be at most 64 characters"
		latRange     = "lat: must be between -90 and 90"
		lonRange     = "lon: must be between -180 and 180"
		confRange    = "confidence: must be between 0 and 1"
	)
	tests := []struct {
		name   string
		modify func(r *read.Read)
		want   []string
	}{
		{name: "valid read", modify: func(*read.Read) {}},

		{name: "plate missing", modify: func(r *read.Read) { r.Plate = "" }, want: []string{"plate: is required"}},
		{name: "plate only separators", modify: func(r *read.Read) { r.Plate = " - " }, want: []string{"plate: is required"}},
		{name: "plate length 1", modify: func(r *read.Read) { r.Plate = "A" }, want: []string{plateLength}},
		{name: "plate length 2", modify: func(r *read.Read) { r.Plate = "A1" }},
		{name: "plate length 10", modify: func(r *read.Read) { r.Plate = "ABCDE12345" }},
		{name: "plate length 11", modify: func(r *read.Read) { r.Plate = "ABCDE123456" }, want: []string{plateLength}},
		{name: "plate length counts normalized form", modify: func(r *read.Read) { r.Plate = " ab-cde 12345 " }},
		{name: "plate underscore", modify: func(r *read.Read) { r.Plate = "AB_12" }, want: []string{plateChars}},
		{name: "plate dot", modify: func(r *read.Read) { r.Plate = "AB.12" }, want: []string{plateChars}},
		{name: "plate non-ASCII letter", modify: func(r *read.Read) { r.Plate = "ÄB12" }, want: []string{plateChars}},
		{name: "plate inner tab", modify: func(r *read.Read) { r.Plate = "AB\t12" }, want: []string{plateChars}},
		{name: "plate lowercase is normalized", modify: func(r *read.Read) { r.Plate = "ab-12c" }},
		{name: "plate too short and invalid character", modify: func(r *read.Read) { r.Plate = "_" }, want: []string{plateLength, plateChars}},

		{name: "timestamp missing", modify: func(r *read.Read) { r.Timestamp = time.Time{} }, want: []string{"timestamp: is required"}},
		{name: "timestamp exactly now", modify: func(r *read.Read) { r.Timestamp = now }},
		{name: "timestamp exactly 5m in the future", modify: func(r *read.Read) { r.Timestamp = now.Add(5 * time.Minute) }},
		{name: "timestamp 5m1ns in the future", modify: func(r *read.Read) { r.Timestamp = now.Add(5*time.Minute + time.Nanosecond) }, want: []string{tooLate}},
		{name: "timestamp far in the past", modify: func(r *read.Read) { r.Timestamp = now.AddDate(-10, 0, 0) }},
		{name: "timestamp in another zone compared as an instant", modify: func(r *read.Read) {
			r.Timestamp = now.Add(5 * time.Minute).In(time.FixedZone("UTC+2", 2*60*60))
		}},

		{name: "camera_id missing", modify: func(r *read.Read) { r.CameraID = "" }, want: []string{"camera_id: is required"}},
		{name: "camera_id blank", modify: func(r *read.Read) { r.CameraID = "  \t " }, want: []string{"camera_id: must not be blank"}},
		{name: "camera_id 64 characters", modify: func(r *read.Read) { r.CameraID = strings.Repeat("c", 64) }},
		{name: "camera_id 65 characters", modify: func(r *read.Read) { r.CameraID = strings.Repeat("c", 65) }, want: []string{cameraTooBig}},
		{name: "camera_id 64 multi-byte characters", modify: func(r *read.Read) { r.CameraID = strings.Repeat("é", 64) }},
		{name: "camera_id 65 multi-byte characters", modify: func(r *read.Read) { r.CameraID = strings.Repeat("é", 65) }, want: []string{cameraTooBig}},

		{name: "lat -90", modify: func(r *read.Read) { r.Lat = -90 }},
		{name: "lat 90", modify: func(r *read.Read) { r.Lat = 90 }},
		{name: "lat below -90", modify: func(r *read.Read) { r.Lat = math.Nextafter(-90, -91) }, want: []string{latRange}},
		{name: "lat above 90", modify: func(r *read.Read) { r.Lat = math.Nextafter(90, 91) }, want: []string{latRange}},
		{name: "lat NaN", modify: func(r *read.Read) { r.Lat = math.NaN() }, want: []string{latRange}},
		{name: "lat +Inf", modify: func(r *read.Read) { r.Lat = math.Inf(1) }, want: []string{latRange}},

		{name: "lon -180", modify: func(r *read.Read) { r.Lon = -180 }},
		{name: "lon 180", modify: func(r *read.Read) { r.Lon = 180 }},
		{name: "lon below -180", modify: func(r *read.Read) { r.Lon = math.Nextafter(-180, -181) }, want: []string{lonRange}},
		{name: "lon above 180", modify: func(r *read.Read) { r.Lon = math.Nextafter(180, 181) }, want: []string{lonRange}},
		{name: "lon NaN", modify: func(r *read.Read) { r.Lon = math.NaN() }, want: []string{lonRange}},
		{name: "lon -Inf", modify: func(r *read.Read) { r.Lon = math.Inf(-1) }, want: []string{lonRange}},

		{name: "confidence 0", modify: func(r *read.Read) { r.Confidence = 0 }},
		{name: "confidence 1", modify: func(r *read.Read) { r.Confidence = 1 }},
		{name: "confidence below 0", modify: func(r *read.Read) { r.Confidence = math.Nextafter(0, -1) }, want: []string{confRange}},
		{name: "confidence above 1", modify: func(r *read.Read) { r.Confidence = math.Nextafter(1, 2) }, want: []string{confRange}},
		{name: "confidence NaN", modify: func(r *read.Read) { r.Confidence = math.NaN() }, want: []string{confRange}},
		{name: "confidence +Inf", modify: func(r *read.Read) { r.Confidence = math.Inf(1) }, want: []string{confRange}},

		{name: "ID is not validated", modify: func(r *read.Read) { r.ID = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validRead()
			tt.modify(&r)
			got := problemsOf(t, r.Validate(now))
			if !slices.Equal(got, tt.want) {
				t.Errorf("problems = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadValidateReportsAllProblems(t *testing.T) {
	r := read.Read{
		Plate:      "ab_c-defg-hij",
		Timestamp:  now.Add(time.Hour),
		CameraID:   " ",
		Lat:        -91,
		Lon:        181,
		Confidence: 1.5,
	}
	want := []string{
		"plate: must be 2-10 characters",
		"plate: must contain only A-Z and 0-9",
		"timestamp: must be at most 5 minutes in the future",
		"camera_id: must not be blank",
		"lat: must be between -90 and 90",
		"lon: must be between -180 and 180",
		"confidence: must be between 0 and 1",
	}
	err := r.Validate(now)
	if got := problemsOf(t, err); !slices.Equal(got, want) {
		t.Errorf("problems = %q, want %q", got, want)
	}
	if errors.Is(err, read.ErrInvalidQuery) {
		t.Error("errors.Is(err, ErrInvalidQuery) = true, want false")
	}
	for _, leak := range []string{"ab_c", "AB_C", "DEFG"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("Error() = %q contains plate fragment %q", err.Error(), leak)
		}
	}
}

func TestReadValidateZeroRead(t *testing.T) {
	want := []string{
		"plate: is required",
		"timestamp: is required",
		"camera_id: is required",
	}
	if got := problemsOf(t, read.Read{}.Validate(now)); !slices.Equal(got, want) {
		t.Errorf("problems = %q, want %q", got, want)
	}
}

func TestReadNormalize(t *testing.T) {
	plus2 := time.FixedZone("UTC+2", 2*60*60)
	in := read.Read{
		ID:         "id-1",
		Plate:      " ab-12 c ",
		Timestamp:  time.Date(2026, 12, 9, 14, 0, 0, 0, plus2),
		CameraID:   " cam-1 ",
		Lat:        1.5,
		Lon:        -2.5,
		Confidence: 0.75,
	}
	want := read.Read{
		ID:         "id-1",
		Plate:      "AB12C",
		Timestamp:  time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
		CameraID:   " cam-1 ",
		Lat:        1.5,
		Lon:        -2.5,
		Confidence: 0.75,
	}

	got := in.Normalize()

	if got != want {
		t.Errorf("Normalize() = %+v, want %+v", got, want)
	}
	if got.Timestamp.Location() != time.UTC {
		t.Errorf("Timestamp location = %v, want UTC", got.Timestamp.Location())
	}
	if in.Plate != " ab-12 c " {
		t.Errorf("Normalize modified its receiver: Plate = %q", in.Plate)
	}
}

func TestReadNormalizeTimestampPrecision(t *testing.T) {
	plus2 := time.FixedZone("UTC+2", 2*60*60)
	base := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{name: "whole second unchanged", in: base, want: base},
		{name: "exact microsecond unchanged", in: base.Add(123 * time.Microsecond), want: base.Add(123 * time.Microsecond)},
		{name: "1ns dropped", in: base.Add(time.Nanosecond), want: base},
		{name: "999ns dropped", in: base.Add(999 * time.Nanosecond), want: base},
		{name: "1000ns kept", in: base.Add(1000 * time.Nanosecond), want: base.Add(time.Microsecond)},
		{name: "1999ns truncated not rounded", in: base.Add(1999 * time.Nanosecond), want: base.Add(time.Microsecond)},
		{name: "other zone", in: base.In(plus2).Add(1500 * time.Nanosecond), want: base.Add(time.Microsecond)},
		{name: "before 1970", in: time.Date(1969, 12, 31, 23, 59, 59, 999_999_999, time.UTC), want: time.Date(1969, 12, 31, 23, 59, 59, 999_999_000, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := read.Read{Timestamp: tt.in}.Normalize().Timestamp
			if !got.Equal(tt.want) || got.Location() != time.UTC {
				t.Errorf("Normalize().Timestamp = %v, want %v in UTC", got, tt.want)
			}
		})
	}
}
