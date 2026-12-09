package service_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

func TestRecord(t *testing.T) {
	svc, store, idCalls := newTestService(t)
	plus2 := time.FixedZone("UTC+2", 2*60*60)
	in := read.Read{
		Plate:      " ab-12 c ",
		Timestamp:  time.Date(2040, 1, 1, 13, 30, 0, 0, plus2),
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.10,
		Confidence: 0.9,
	}
	want := read.Read{
		ID:         "id-1",
		Plate:      "AB12C",
		Timestamp:  time.Date(2040, 1, 1, 11, 30, 0, 0, time.UTC),
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.10,
		Confidence: 0.9,
	}

	got, err := svc.Record(context.Background(), in)
	if err != nil {
		t.Fatalf("Record = %v", err)
	}
	if got != want {
		t.Errorf("Record = %+v, want %+v", got, want)
	}
	if got.Timestamp.Location() != time.UTC {
		t.Errorf("Timestamp location = %v, want UTC", got.Timestamp.Location())
	}
	if store.saveCalls != 1 || *idCalls != 1 {
		t.Errorf("saveCalls = %d, idCalls = %d, want 1 and 1", store.saveCalls, *idCalls)
	}
	if stored := store.reads["id-1"]; stored != want {
		t.Errorf("stored read = %+v, want %+v", stored, want)
	}
}

func TestRecordTruncatesTimestamp(t *testing.T) {
	tests := []struct {
		name    string
		in      time.Time
		want    time.Time
		wantErr bool
	}{
		{name: "sub-microsecond part dropped", in: fixedNow.Add(-time.Hour + 1999*time.Nanosecond), want: fixedNow.Add(-time.Hour + time.Microsecond)},
		{name: "exact microsecond unchanged", in: fixedNow.Add(-time.Hour + 7*time.Microsecond), want: fixedNow.Add(-time.Hour + 7*time.Microsecond)},
		{name: "future limit plus 999ns rejected before truncation", in: fixedNow.Add(read.MaxFutureSkew + 999*time.Nanosecond), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			r := validRead()
			r.Timestamp = tt.in

			got, err := svc.Record(context.Background(), r)
			if tt.wantErr {
				if !errors.Is(err, read.ErrInvalidRead) || store.saveCalls != 0 {
					t.Fatalf("Record = %v with %d saves, want ErrInvalidRead and no save", err, store.saveCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("Record = %v", err)
			}
			if !got.Timestamp.Equal(tt.want) {
				t.Errorf("returned Timestamp = %v, want %v", got.Timestamp, tt.want)
			}
			if stored := store.reads[got.ID].Timestamp; !stored.Equal(tt.want) {
				t.Errorf("stored Timestamp = %v, want %v", stored, tt.want)
			}
		})
	}
}

func TestRecordUsesInjectedClock(t *testing.T) {
	tests := []struct {
		name      string
		timestamp time.Time
		wantErr   bool
	}{
		{name: "after the real clock but valid for the injected one", timestamp: fixedNow},
		{name: "exactly 5 minutes ahead of the injected clock", timestamp: fixedNow.Add(5 * time.Minute)},
		{name: "5 minutes and 1ns ahead of the injected clock", timestamp: fixedNow.Add(5*time.Minute + time.Nanosecond), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			r := validRead()
			r.Timestamp = tt.timestamp

			_, err := svc.Record(context.Background(), r)
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("Record error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, read.ErrInvalidRead) {
				t.Errorf("errors.Is(err, ErrInvalidRead) = false for %v", err)
			}
			wantSaves := 1
			if tt.wantErr {
				wantSaves = 0
			}
			if store.saveCalls != wantSaves {
				t.Errorf("saveCalls = %d, want %d", store.saveCalls, wantSaves)
			}
		})
	}
}

func TestRecordInvalid(t *testing.T) {
	tests := []struct {
		name   string
		modify func(r *read.Read)
		want   []string
	}{
		{name: "plate missing", modify: func(r *read.Read) { r.Plate = "" }, want: []string{"plate: is required"}},
		{name: "plate too short", modify: func(r *read.Read) { r.Plate = "A" }, want: []string{"plate: must be 2-10 characters"}},
		{name: "plate too long", modify: func(r *read.Read) { r.Plate = "ABCDE123456" }, want: []string{"plate: must be 2-10 characters"}},
		{name: "plate bad character", modify: func(r *read.Read) { r.Plate = "AB_12" }, want: []string{"plate: must contain only A-Z and 0-9"}},
		{name: "timestamp missing", modify: func(r *read.Read) { r.Timestamp = time.Time{} }, want: []string{"timestamp: is required"}},
		{name: "timestamp too far ahead", modify: func(r *read.Read) { r.Timestamp = fixedNow.Add(time.Hour) }, want: []string{"timestamp: must be at most 5 minutes in the future"}},
		{name: "camera_id missing", modify: func(r *read.Read) { r.CameraID = "" }, want: []string{"camera_id: is required"}},
		{name: "camera_id blank", modify: func(r *read.Read) { r.CameraID = "   " }, want: []string{"camera_id: must not be blank"}},
		{name: "camera_id 65 characters", modify: func(r *read.Read) { r.CameraID = strings.Repeat("c", 65) }, want: []string{"camera_id: must be at most 64 characters"}},
		{name: "lat out of range", modify: func(r *read.Read) { r.Lat = 90.5 }, want: []string{"lat: must be between -90 and 90"}},
		{name: "lon out of range", modify: func(r *read.Read) { r.Lon = -180.5 }, want: []string{"lon: must be between -180 and 180"}},
		{name: "confidence out of range", modify: func(r *read.Read) { r.Confidence = math.Nextafter(1, 2) }, want: []string{"confidence: must be between 0 and 1"}},
		{name: "every problem at once", modify: func(r *read.Read) {
			*r = read.Read{Plate: "_", Timestamp: fixedNow.Add(time.Hour), CameraID: " ", Lat: -91, Lon: 181, Confidence: -0.1}
		}, want: []string{
			"plate: must be 2-10 characters",
			"plate: must contain only A-Z and 0-9",
			"timestamp: must be at most 5 minutes in the future",
			"camera_id: must not be blank",
			"lat: must be between -90 and 90",
			"lon: must be between -180 and 180",
			"confidence: must be between 0 and 1",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, idCalls := newTestService(t)
			r := validRead()
			tt.modify(&r)

			got, err := svc.Record(context.Background(), r)
			if !errors.Is(err, read.ErrInvalidRead) {
				t.Fatalf("errors.Is(err, ErrInvalidRead) = false for %v", err)
			}
			var ve *read.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("errors.As(err, *ValidationError) = false for %v", err)
			}
			if !slices.Equal(ve.Problems, tt.want) {
				t.Errorf("problems = %q, want %q", ve.Problems, tt.want)
			}
			if got != (read.Read{}) {
				t.Errorf("Record returned %+v, want zero Read", got)
			}
			if store.saveCalls != 0 {
				t.Errorf("saveCalls = %d, want 0", store.saveCalls)
			}
			if *idCalls != 0 {
				t.Errorf("idCalls = %d, want 0: no ID for an invalid read", *idCalls)
			}
		})
	}
}

func TestRecordIgnoresClientID(t *testing.T) {
	tests := []struct {
		name     string
		clientID string
	}{
		{name: "client-chosen ID", clientID: "client-chosen"},
		{name: "ID the server would generate", clientID: "id-1"},
		{name: "empty ID", clientID: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			r := validRead()
			r.ID = tt.clientID

			got, err := svc.Record(context.Background(), r)
			if err != nil {
				t.Fatalf("Record = %v", err)
			}
			if got.ID != "id-1" {
				t.Errorf("ID = %q, want the server-generated %q", got.ID, "id-1")
			}
			if _, ok := store.reads["id-1"]; !ok || len(store.reads) != 1 {
				t.Errorf("store holds %v, want only id-1", store.reads)
			}
		})
	}
}

func TestRecordGivesEachReadANewID(t *testing.T) {
	svc, store, _ := newTestService(t)
	for i, want := range []string{"id-1", "id-2", "id-3"} {
		got, err := svc.Record(context.Background(), validRead())
		if err != nil {
			t.Fatalf("Record #%d = %v", i+1, err)
		}
		if got.ID != want {
			t.Errorf("Record #%d ID = %q, want %q", i+1, got.ID, want)
		}
	}
	if len(store.reads) != 3 {
		t.Errorf("store holds %d reads, want 3", len(store.reads))
	}
}

func TestRecordWrapsStoreError(t *testing.T) {
	errBoom := errors.New("disk on fire")
	svc, store, _ := newTestService(t)
	store.saveErr = errBoom

	got, err := svc.Record(context.Background(), validRead())
	if !errors.Is(err, errBoom) {
		t.Fatalf("errors.Is(err, errBoom) = false for %v", err)
	}
	if errors.Is(err, read.ErrInvalidRead) {
		t.Errorf("store error matches ErrInvalidRead, want only the store error")
	}
	if !strings.HasPrefix(err.Error(), "service: record read id-1: ") {
		t.Errorf("error = %q, want the service prefix and the read ID", err.Error())
	}
	if got != (read.Read{}) {
		t.Errorf("Record returned %+v, want zero Read", got)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		modify func(r *read.Read)
		want   []string
	}{
		{name: "valid read", modify: func(*read.Read) {}},
		{name: "messy plate is normalized first", modify: func(r *read.Read) { r.Plate = " ab-12 c " }},
		{name: "valid for the injected clock, not the real one", modify: func(r *read.Read) { r.Timestamp = fixedNow.Add(5 * time.Minute) }},
		{name: "5 minutes and 1ns ahead of the injected clock", modify: func(r *read.Read) { r.Timestamp = fixedNow.Add(5*time.Minute + time.Nanosecond) },
			want: []string{"timestamp: must be at most 5 minutes in the future"}},
		{name: "zero values of missing fields", modify: func(r *read.Read) { *r = read.Read{} },
			want: []string{"plate: is required", "timestamp: is required", "camera_id: is required"}},
		{name: "several problems", modify: func(r *read.Read) { r.Plate = "_"; r.Lat = 91 },
			want: []string{"plate: must be 2-10 characters", "plate: must contain only A-Z and 0-9", "lat: must be between -90 and 90"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, idCalls := newTestService(t)
			r := validRead()
			tt.modify(&r)

			err := svc.Validate(r)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("Validate = %v, want nil", err)
				}
			} else {
				if !errors.Is(err, read.ErrInvalidRead) {
					t.Fatalf("errors.Is(err, ErrInvalidRead) = false for %v", err)
				}
				var ve *read.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("errors.As(err, *ValidationError) = false for %v", err)
				}
				if !slices.Equal(ve.Problems, tt.want) {
					t.Errorf("problems = %q, want %q", ve.Problems, tt.want)
				}
			}
			if store.saveCalls != 0 || *idCalls != 0 {
				t.Errorf("saveCalls = %d, idCalls = %d, want 0 and 0: Validate must not save or generate IDs", store.saveCalls, *idCalls)
			}
		})
	}
}
