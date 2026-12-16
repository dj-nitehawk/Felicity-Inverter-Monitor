package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := New(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(4 * time.Second):
		t.Fatal("timed out")
	}
	var zero T
	return zero
}

func TestOpenArray(t *testing.T) {
	next := make(chan struct{})
	closed := make(chan struct{})
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" {
			t.Errorf("unexpected %s", r.URL)
		}
		fmt.Fprint(w, `[{"o":123,"l":3}`)
		w.(http.Flusher).Flush()
		select {
		case <-next:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, `,{"o":0,"l":3}`)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(closed)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	values := make(chan int, 2)
	go c.WatchStatus(ctx, func(v InverterStatus, err error) {
		if err != nil || v.WorkingMode != 3 {
			t.Errorf("bad reading %+v %v", v, err)
		}
		values <- *v.LoadWatts
	})
	if receive(t, values) != 123 {
		t.Fatal("first reading")
	}
	close(next)
	if receive(t, values) != 0 {
		t.Fatal("second reading")
	}
	cancel()
	receive(t, closed)
}

func TestReconnect(t *testing.T) {
	var calls, active atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if active.Add(1) != 1 || r.URL.Path != "/api/bms-status" {
			t.Error("unexpected stream")
		}
		defer active.Add(-1)
		if calls.Add(1) == 1 {
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `[{"f":{"16":3.321},"j":{"key":16,"value":3.321}}`)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.WatchBMS(ctx, func(v BMSStatus, err error) {
			if err != nil {
				if err.Error() != "BMS disconnected" {
					t.Error(err)
				}
				return
			}
			if v.Cells[16] != 3.321 || v.MaxCell.Key != 16 {
				t.Error(v)
			}
			cancel()
		})
	}()
	receive(t, done)
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
}

func TestStreamErrorDoesNotWaitForBody(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := stream(ctx, c, "status", func(InverterStatus) { t.Error("unexpected reading") })
	if ctx.Err() != nil || err == nil {
		t.Fatalf("expected an immediate HTTP error, got %v (context %v)", err, ctx.Err())
	}
}

func TestBrokenStream(t *testing.T) {
	for _, data := range []string{"", "{}", "[]", "[null]", "[{}]", `[{"error":"offline"}]`, `[{"o":null}]`, "[bad", "[{"} {
		c := fixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, data) })
		if stream(t.Context(), c, "status", func(InverterStatus) { t.Error("bad reading") }) == nil {
			t.Errorf("accepted %q", data)
		}
	}
}

func TestMissingCells(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[{"error":"offline"}]`) })
	if stream(t.Context(), c, "bms-status", func(BMSStatus) { t.Error("unexpected reading") }) == nil {
		t.Error("accepted missing cells")
	}
}

func TestDayNumber(t *testing.T) {
	for _, tc := range []struct {
		date string
		want int
	}{
		{"0001-01-01T00:00:00Z", 0}, {"1970-01-01T00:01:00+14:00", 719162},
		{"1969-12-31T23:59:00-12:00", 719161}, {"2000-02-29T23:59:00Z", 730178},
		{"2024-03-01T00:00:00+05:30", 738945},
	} {
		d, err := time.Parse(time.RFC3339, tc.date)
		if err != nil || DayNumber(d) != tc.want {
			t.Errorf("%s: %d %v", tc.date, DayNumber(d), err)
		}
	}
}

func TestDay(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pv-log/get-pv-for-day/719162" {
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `{"dayName":"Thursday January 01","wattPeaks":[{"Time":"10:00","Watts":552}],"graphRange":[0,720],"graphTickCount":144,"totalKiloWattHours":1.32}`)
	})
	epoch := time.Unix(0, 0).UTC()
	day, err := c.Day(t.Context(), epoch)
	if err != nil || day.WattPeaks[0].Watts != 552 || day.TotalKiloWattHours != 1.32 {
		t.Fatal(day, err)
	}
	if _, err = c.Day(t.Context(), epoch.AddDate(0, 0, 1)); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}
