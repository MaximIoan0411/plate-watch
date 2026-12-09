package service_test

import (
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/service"
)

func TestNewPanicsOnNil(t *testing.T) {
	store := newFakeStore()
	tests := []struct {
		name  string
		store read.Store
		now   func() time.Time
		newID func() string
		want  string
	}{
		{name: "nil store", now: fixedClock, newID: service.NewID, want: "service: New called with a nil store"},
		{name: "nil clock", store: store, newID: service.NewID, want: "service: New called with a nil clock"},
		{name: "nil ID generator", store: store, now: fixedClock, want: "service: New called with a nil ID generator"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != tt.want {
					t.Errorf("panic = %v, want %q", got, tt.want)
				}
			}()
			service.New(tt.store, tt.now, tt.newID)
		})
	}
}

func TestNewAcceptsProductionDependencies(t *testing.T) {
	if svc := service.New(newFakeStore(), time.Now, service.NewID); svc == nil {
		t.Fatal("New returned nil")
	}
}
