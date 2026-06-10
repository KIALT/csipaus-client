package csipaus

import "encoding/json"

type ActiveControlLimitSnapshot struct {
	OpModExpLimW  *NumericControlLimitSnapshot `json:"opModExpLimW,omitempty"`
	OpModImpLimW  *NumericControlLimitSnapshot `json:"opModImpLimW,omitempty"`
	OpModGenLimW  *NumericControlLimitSnapshot `json:"opModGenLimW,omitempty"`
	OpModLoadLimW *NumericControlLimitSnapshot `json:"opModLoadLimW,omitempty"`
	OpModConnect  *BoolControlLimitSnapshot    `json:"opModConnect,omitempty"`
	OpModEnergize *BoolControlLimitSnapshot    `json:"opModEnergize,omitempty"`
}

type NumericControlLimitSnapshot struct {
	Source LimitSource `json:"source"`
	Value  float64     `json:"value"`
}

type BoolControlLimitSnapshot struct {
	Source LimitSource `json:"source"`
	Value  bool        `json:"value"`
}

func NewActiveControlLimitSnapshot(limits ActiveLimits) ActiveControlLimitSnapshot {
	return ActiveControlLimitSnapshot{
		OpModExpLimW:  numericControlLimitSnapshot(limits.OpModExpLimW),
		OpModImpLimW:  numericControlLimitSnapshot(limits.OpModImpLimW),
		OpModGenLimW:  numericControlLimitSnapshot(limits.OpModGenLimW),
		OpModLoadLimW: numericControlLimitSnapshot(limits.OpModLoadLimW),
		OpModConnect:  boolControlLimitSnapshot(limits.OpModConnect),
		OpModEnergize: boolControlLimitSnapshot(limits.OpModEnergize),
	}
}

func (s ActiveControlLimitSnapshot) JSON() ([]byte, error) {
	return json.Marshal(s)
}

func (s ActiveControlLimitSnapshot) Empty() bool {
	return s.OpModExpLimW == nil &&
		s.OpModImpLimW == nil &&
		s.OpModGenLimW == nil &&
		s.OpModLoadLimW == nil &&
		s.OpModConnect == nil &&
		s.OpModEnergize == nil
}

func numericControlLimitSnapshot(limit *NumericLimit) *NumericControlLimitSnapshot {
	if limit == nil {
		return nil
	}
	return &NumericControlLimitSnapshot{Source: limit.Source, Value: limit.Watts}
}

func boolControlLimitSnapshot(limit *BoolLimit) *BoolControlLimitSnapshot {
	if limit == nil {
		return nil
	}
	return &BoolControlLimitSnapshot{Source: limit.Source, Value: limit.Value}
}
