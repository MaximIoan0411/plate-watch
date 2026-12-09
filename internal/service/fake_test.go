package service_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/service"
)

// fakeStore is a hand-written read.Store for service tests. It keeps reads in
// a map, follows the port's contract for Get and Search, records every call,
// and returns the injected errors when they are set. It is not safe for
// concurrent use; service tests are sequential.
type fakeStore struct {
	reads map[string]read.Read

	saveErr   error
	getErr    error
	searchErr error

	saveCalls   int
	getCalls    int
	searchCalls int
	lastQuery   read.Query
}

var _ read.Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{reads: make(map[string]read.Read)}
}

func (f *fakeStore) Save(_ context.Context, r read.Read) error {
	f.saveCalls++
	if f.saveErr != nil {
		return f.saveErr
	}
	if r.ID == "" {
		return fmt.Errorf("fake: empty ID")
	}
	if _, exists := f.reads[r.ID]; exists {
		return fmt.Errorf("fake: duplicate ID %s", r.ID)
	}
	f.reads[r.ID] = r
	return nil
}

func (f *fakeStore) Get(_ context.Context, id string) (read.Read, error) {
	f.getCalls++
	if f.getErr != nil {
		return read.Read{}, f.getErr
	}
	r, ok := f.reads[id]
	if !ok {
		return read.Read{}, fmt.Errorf("fake: %w", read.ErrNotFound)
	}
	return r, nil
}

func (f *fakeStore) Search(_ context.Context, q read.Query) ([]read.Read, error) {
	f.searchCalls++
	f.lastQuery = q
	if f.searchErr != nil {
		return nil, f.searchErr
	}
	out := make([]read.Read, 0)
	for _, r := range f.reads {
		if r.Plate == q.Plate && q.Contains(r.Timestamp) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b read.Read) int {
		if c := a.Timestamp.Compare(b.Timestamp); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

// fixedNow is the time every test clock returns. It is in the future relative
// to when these tests were written, so a test that passes proves the service
// uses the injected clock and not time.Now.
var fixedNow = time.Date(2040, 1, 1, 12, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return fixedNow }

// seqIDs returns an ID generator that yields "id-1", "id-2", ... and counts
// its calls in *calls.
func seqIDs(calls *int) func() string {
	return func() string {
		*calls++
		return fmt.Sprintf("id-%d", *calls)
	}
}

// newTestService returns a Service over a fresh fakeStore with the fixed
// clock and a sequential ID generator, plus the store and the ID call counter.
func newTestService(t *testing.T) (*service.Service, *fakeStore, *int) {
	t.Helper()
	store := newFakeStore()
	idCalls := new(int)
	return service.New(store, fixedClock, seqIDs(idCalls)), store, idCalls
}

func validRead() read.Read {
	return read.Read{
		Plate:      "AB12C",
		Timestamp:  fixedNow.Add(-time.Minute),
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.10,
		Confidence: 0.9,
	}
}
