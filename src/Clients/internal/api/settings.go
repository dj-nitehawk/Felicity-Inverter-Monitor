package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type CurrentSettings struct {
	ChargePriority           int
	OutputPriority           int
	MaxACChargeCurrent       int
	MaxCombinedChargeCurrent int
	BackToGridVoltage        float64
	DischargeCuttOffVoltage  float64
	BulkChargeVoltage        float64
	FloatChargeVoltage       float64
	BackToBatteryVoltage     float64
	SystemSpec               *SystemSpec
}

type SystemSpec struct {
	PVMaxCapacity         int32   `json:"pV_MaxCapacity"`
	BatteryCapacity       int32   `json:"batteryCapacity"`
	BatteryNominalVoltage float64 `json:"batteryNominalVoltage"`
	SunlightStartHour     int32   `json:"sunlightStartHour"`
	SunlightEndHour       int32   `json:"sunlightEndHour"`
}

func (c *Client) Settings(ctx context.Context) (CurrentSettings, error) {
	var settings CurrentSettings
	err := c.request(ctx, "settings/get-setting-values", nil, &settings)
	if err == nil && settings.SystemSpec == nil {
		err = errors.New("missing system specifications")
	}
	return settings, err
}

func (s SystemSpec) Validate() error {
	switch {
	case s.PVMaxCapacity <= 100:
		return errors.New("PV capacity must exceed 100 W")
	case s.BatteryCapacity <= 0:
		return errors.New("battery capacity must be positive")
	case math.IsNaN(s.BatteryNominalVoltage) || math.IsInf(s.BatteryNominalVoltage, 0) || s.BatteryNominalVoltage <= 5:
		return errors.New("battery voltage must exceed 5 V")
	case s.SunlightStartHour < 0 || s.SunlightEndHour > 24 || s.SunlightStartHour >= s.SunlightEndHour:
		return errors.New("daylight hours must be between 0 and 24, with start before end")
	}
	return nil
}

func (c *Client) SaveSystem(ctx context.Context, spec SystemSpec) error {
	if err := spec.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return c.request(ctx, "settings/set-system-spec", body, nil)
}

// The server accepts the Setting enum name and scales voltages to tenths
// before writing an unsigned register. Reject values it would truncate.
func settingValue(name, text string) (string, error) {
	text = strings.TrimSpace(text)
	limit := 255
	switch name {
	case "OutputPriority":
		limit = 2
	case "ChargePriority":
		limit = 3
	case "UtilityChargeCurrent", "CombinedChargeCurrent":
	case "BulkVoltage", "FloatVoltage", "DischargeCutOff", "BackToGrid", "BackToBattery":
		v, err := strconv.ParseFloat(text, 64)
		if err != nil || len(text) > 4 || strings.Trim(text, "0123456789.") != "" || v*10 != math.Trunc(v*10) {
			return "", errors.New("enter a voltage with at most four characters and one decimal place")
		}
		if v*10 > math.MaxUint16 {
			return "", errors.New("voltage exceeds the inverter register range")
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", errors.New("unknown setting")
	}
	n, err := strconv.ParseUint(text, 10, 8)
	if err != nil || len(text) > 4 || n > uint64(limit) {
		return "", fmt.Errorf("enter a whole number from 0 to %d", limit)
	}
	return strconv.Itoa(int(n)), nil
}

func (c *Client) SaveSetting(ctx context.Context, name, text string) error {
	value, err := settingValue(name, text)
	if err != nil {
		return err
	}
	var ok bool
	if err := c.request(ctx, "settings/set-setting/"+name+"/"+value, nil, &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("inverter rejected the setting")
	}
	return nil
}
