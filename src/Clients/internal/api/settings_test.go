package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestServerURL(t *testing.T) {
	for _, invalid := range []string{"", "localhost:123", "ftp://host", "https://user:password@host", "http://host/?q", "https://host/#settings"} {
		if _, err := New(invalid); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
	c, err := New(" https://host:80/inverter/// ")
	if err != nil || c.BaseURL != "https://host:80/inverter" {
		t.Fatal(c, err)
	}
}

func TestSaveRequests(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.Method + " " + r.URL.Path {
		case "GET /api/settings/get-setting-values":
			fmt.Fprint(w, `{"maxACChargeCurrent":10,"dischargeCuttOffVoltage":48.2,"systemSpec":{"pV_MaxCapacity":4500,"batteryCapacity":332,"batteryNominalVoltage":51.2,"sunlightStartHour":6,"sunlightEndHour":18}}`)
		case "GET /api/settings/set-setting/BulkVoltage/54.1", "GET /api/settings/set-setting/OutputPriority/2":
			fmt.Fprint(w, "true")
		case "POST /api/settings/set-system-spec":
			var data map[string]float64
			err := json.NewDecoder(r.Body).Decode(&data)
			if err != nil || r.Header.Get("Content-Type") != "application/json" || len(data) != 5 || data["pV_MaxCapacity"] != 4500 || data["batteryNominalVoltage"] != 51.2 || data["batteryCapacity"] != 332 || data["sunlightStartHour"] != 6 || data["sunlightEndHour"] != 18 {
				t.Errorf("bad spec %v %v", data, err)
			}
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	})
	s, err := c.Settings(t.Context())
	if err != nil || s.MaxACChargeCurrent != 10 || s.DischargeCuttOffVoltage != 48.2 {
		t.Fatal(s, err)
	}
	if err = c.SaveSetting(t.Context(), "BulkVoltage", "54.1"); err != nil {
		t.Fatal(err)
	}
	if err = c.SaveSetting(t.Context(), "OutputPriority", "2"); err != nil {
		t.Fatal(err)
	}
	if err = c.SaveSystem(t.Context(), *s.SystemSpec); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 {
		t.Error(calls.Load())
	}
}

func TestSaveFailures(t *testing.T) {
	var calls atomic.Int32
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, "false")
		case 2:
			fmt.Fprint(w, "true false")
		case 3:
			http.Redirect(w, r, "/replay", 307)
		case 4:
			http.Error(w, "Invalid daylight hours", 400)
		default:
			t.Error("unexpected retry")
		}
	})
	for range 3 {
		if err := c.SaveSetting(t.Context(), "ChargePriority", "3"); err == nil {
			t.Fatal("expected failure")
		}
	}
	err := c.SaveSystem(t.Context(), SystemSpec{1000, 100, 25.6, 6, 18})
	if err == nil || !strings.Contains(err.Error(), "Invalid daylight hours") {
		t.Error(err)
	}
	if calls.Load() != 4 {
		t.Error(calls.Load())
	}
}

func TestOversizedSaveResponse(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "true", strings.Repeat(" ", (2<<20)-4), "false")
	})
	if err := c.SaveSetting(t.Context(), "OutputPriority", "1"); err == nil {
		t.Fatal("accepted a truncated response as confirmation")
	}
}

func TestValidation(t *testing.T) {
	c := fixture(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid setting sent") })
	for _, tc := range [][2]string{{"OutputPriority", "3"}, {"ChargePriority", "4"}, {"UtilityChargeCurrent", "1.5"}, {"CombinedChargeCurrent", "256"}, {"UtilityChargeCurrent", "-1"}, {"BulkVoltage", "NaN"}, {"BulkVoltage", "9999"}, {"FloatVoltage", "-1"}, {"BackToBattery", "54.23"}, {"BackToGrid", "1.23"}, {"DischargeCutOff", ""}, {"Bad", "0"}} {
		if err := c.SaveSetting(t.Context(), tc[0], tc[1]); err == nil {
			t.Error(tc)
		}
	}
	for _, spec := range []SystemSpec{{101, 0, 25, 0, 24}, {101, -1, 25, 0, 24}, {100, 1, 25, 0, 24}, {101, 1, 5, 0, 24}, {101, 1, 6, -1, 20}, {101, 1, 6, 0, 25}, {101, 1, 6, 6, 6}, {101, 1, 6, 20, 19}, {101, 1, math.NaN(), 0, 24}} {
		if err := c.SaveSystem(t.Context(), spec); err == nil {
			t.Error(spec)
		}
	}
	if err := (SystemSpec{101, 100, 5.1, 0, 24}).Validate(); err != nil {
		t.Error(err)
	}
}
