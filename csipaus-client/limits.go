package csipaus

import (
	"errors"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

var ErrMultipleActiveSchedules = errors.New("multiple active control schedules found")

type NumericLimit struct {
	Source     LimitSource
	Multiplier int
	Value      int64
	Watts      float64
}

type BoolLimit struct {
	Source LimitSource
	Value  bool
}

type LimitSource string

const (
	LimitSourceActive              LimitSource = "active"
	LimitSourceDefault             LimitSource = "default"
	LimitSourceFixedDefault        LimitSource = "fixedDefault"
	LimitSourceBatteryChargeBuffer LimitSource = "batteryChargeBuffer"
)

type ActiveLimits struct {
	OpModExpLimW  *NumericLimit
	OpModImpLimW  *NumericLimit
	OpModGenLimW  *NumericLimit
	OpModLoadLimW *NumericLimit
	OpModConnect  *BoolLimit
	OpModEnergize *BoolLimit
}

type FixedDefaultLimits struct {
	ExportLimitWatts *float64
	ImportLimitWatts *float64
}

func numericLimit(source LimitSource, value *models.ActivePower) *NumericLimit {
	if value == nil {
		return nil
	}
	return &NumericLimit{
		Source:     source,
		Multiplier: value.Multiplier,
		Value:      value.Value,
		Watts:      value.Watts(),
	}
}

func boolLimit(source LimitSource, value *bool) *BoolLimit {
	if value == nil {
		return nil
	}
	return &BoolLimit{Source: source, Value: *value}
}

func fixedDefaultNumericLimit(value *float64) *NumericLimit {
	if value == nil {
		return nil
	}
	return &NumericLimit{
		Source:     LimitSourceFixedDefault,
		Multiplier: 0,
		Value:      int64(*value),
		Watts:      *value,
	}
}
