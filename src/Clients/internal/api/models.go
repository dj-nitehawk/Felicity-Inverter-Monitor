package api

import "time"

// InverterStatus and BMSStatus use the short JSON keys from Shared/Models.
type InverterStatus struct {
	ChargeRate         float64 `json:"b"`
	ChargeCurrent      int     `json:"c"`
	ChargeWatts        int     `json:"d"`
	DischargeRate      float64 `json:"e"`
	DischargeCurrent   int     `json:"f"`
	DischargePotential int     `json:"g"`
	DischargeWatts     int     `json:"h"`
	BatteryVoltage     float64 `json:"i"`
	GridWatts          int     `json:"j"`
	WorkingMode        int     `json:"l"`
	LoadCurrent        float64 `json:"m"`
	LoadPercentage     int     `json:"n"`
	LoadWatts          *int    `json:"o"`
	OutputVoltage      float64 `json:"p"`
	PVCurrent          float64 `json:"q"`
	PVVoltage          float64 `json:"r"`
	PVWatts            int     `json:"s"`
	PVPotential        int     `json:"u"`
	ChargeMode         int     `json:"v"`
}

// Zero watts is a valid reading. A missing load is not.
func (s InverterStatus) valid() bool { return s.LoadWatts != nil }

type Cell struct {
	Key   int
	Value float64
}

type BMSStatus struct {
	AvailableCapacity  float64         `json:"a"`
	AvgCellVoltage     float64         `json:"b"`
	AvgCurrentAmps     float64         `json:"c"`
	CapacityPct        int             `json:"d"`
	CellDiff           float64         `json:"e"`
	Cells              map[int]float64 `json:"f"`
	CRate              float64         `json:"g"`
	IsCharging         bool            `json:"h"`
	MaxCell            Cell            `json:"j"`
	MinCell            Cell            `json:"k"`
	MosTemp            float64         `json:"l"`
	PackCapacity       int             `json:"m"`
	PackVoltage        float64         `json:"n"`
	Temp1              float64         `json:"o"`
	Temp2              float64         `json:"p"`
	TimeHrs            int             `json:"q"`
	TimeMins           int             `json:"r"`
	IsWarning          bool            `json:"s"`
	AvgPowerWatts      int             `json:"t"`
	PackNominalVoltage float64         `json:"u"`
}

func (s BMSStatus) valid() bool { return s.Cells != nil }

type PVDay struct {
	DayNumber          int
	DayName            string
	TotalKiloWattHours float64
	WattPeaks          []WattPeak
	GraphTickCount     int
	GraphRange         []int
}

type WattPeak struct {
	Time  string
	Watts int
}

func DayNumber(date time.Time) int {
	y, m, d := date.Date()
	return 719162 + int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()/86400)
}
