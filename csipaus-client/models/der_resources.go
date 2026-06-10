package models

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type DERControlType uint32

const (
	DERControlTypeChargeMode    DERControlType = 1 << 0
	DERControlTypeDischargeMode DERControlType = 1 << 1
	DERControlTypeOpModConnect  DERControlType = 1 << 2
	DERControlTypeOpModEnergize DERControlType = 1 << 3
	DERControlTypeOpModFixedW   DERControlType = 1 << 7
	DERControlTypeOpModMaxLimW  DERControlType = 1 << 20
	DERControlTypeOpModTargetW  DERControlType = 1 << 22
	DERControlTypeOpModVoltVar  DERControlType = 1 << 23
	DERControlTypeOpModVoltWatt DERControlType = 1 << 24
	DERControlTypeOpModWattPF   DERControlType = 1 << 25
	DERControlTypeOpModWattVar  DERControlType = 1 << 26
)

type DOEControlType uint8

const (
	DOEControlTypeOpModExpLimW  DOEControlType = 1 << 0
	DOEControlTypeOpModImpLimW  DOEControlType = 1 << 1
	DOEControlTypeOpModGenLimW  DOEControlType = 1 << 2
	DOEControlTypeOpModLoadLimW DOEControlType = 1 << 3
)

type ConnectStatusValue uint8

const (
	ConnectStatusConnected ConnectStatusValue = 1 << 0
	ConnectStatusAvailable ConnectStatusValue = 1 << 1
	ConnectStatusOperating ConnectStatusValue = 1 << 2
	ConnectStatusTest      ConnectStatusValue = 1 << 3
	ConnectStatusFault     ConnectStatusValue = 1 << 4
)

type OperationalModeStatusValue int

const (
	OperationalModeStatusNotApplicable   OperationalModeStatusValue = 0
	OperationalModeStatusOff             OperationalModeStatusValue = 1
	OperationalModeStatusOperationalMode OperationalModeStatusValue = 2
	OperationalModeStatusTestMode        OperationalModeStatusValue = 3
)

type DERType int

type PowerFactor struct {
	Displacement int
	Multiplier   int
}

type DERCapability struct {
	Href                 string
	PollRate             int
	ModesSupported       DERControlType
	DOEModesSupported    DOEControlType
	Type                 DERType
	RtgMaxVA             ActivePower
	RtgMaxW              ActivePower
	RtgMaxVar            ActivePower
	RtgMaxVarNeg         *ActivePower
	RtgMinPFOverExcited  *PowerFactor
	RtgMinPFUnderExcited *PowerFactor
	RtgVNom              *ActivePower
}

type DERSettings struct {
	Href            string
	PollRate        int
	UpdatedTime     time.Time
	ModesEnabled    DERControlType
	DOEModesEnabled DOEControlType
	SetGradW        int
	SetMaxVA        *ActivePower
	SetMaxW         ActivePower
	SetMaxVar       *ActivePower
}

type DERStatus struct {
	Href                  string
	PollRate              int
	ReadingTime           time.Time
	OperationalModeStatus OperationalModeStatus
	GenConnectStatus      ConnectStatus
	StorConnectStatus     *ConnectStatus
	StateOfChargeStatus   *StateOfChargeStatus
	StorageModeStatus     *StorageModeStatus
}

type DERAvailability struct {
	Href        string
	PollRate    int
	ReadingTime time.Time
}

type ConnectStatus struct {
	DateTime time.Time
	Value    ConnectStatusValue
}

type OperationalModeStatus struct {
	DateTime time.Time
	Value    OperationalModeStatusValue
}

type StateOfChargeStatus struct {
	DateTime time.Time
	Value    int
}

type StorageModeStatus struct {
	DateTime time.Time
	Value    int
}

func (d DERCapability) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "DERCapability"
	start.Attr = []xml.Attr{
		{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace},
		{Name: xml.Name{Local: "xmlns:csipaus"}, Value: CSIPAUSNamespace},
	}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "modesSupported", fmt.Sprintf("%08X", uint32(d.ModesSupported))); err != nil {
		return err
	}
	if err := encodeActivePowerElement(encoder, "rtgMaxVA", d.RtgMaxVA); err != nil {
		return err
	}
	if err := encodeActivePowerElement(encoder, "rtgMaxVar", d.RtgMaxVar); err != nil {
		return err
	}
	if d.RtgMaxVarNeg != nil {
		if err := encodeActivePowerElement(encoder, "rtgMaxVarNeg", *d.RtgMaxVarNeg); err != nil {
			return err
		}
	}
	if err := encodeActivePowerElement(encoder, "rtgMaxW", d.RtgMaxW); err != nil {
		return err
	}
	if d.RtgMinPFOverExcited != nil {
		if err := encodePowerFactorElement(encoder, "rtgMinPFOverExcited", *d.RtgMinPFOverExcited); err != nil {
			return err
		}
	}
	if d.RtgMinPFUnderExcited != nil {
		if err := encodePowerFactorElement(encoder, "rtgMinPFUnderExcited", *d.RtgMinPFUnderExcited); err != nil {
			return err
		}
	}
	if d.RtgVNom != nil {
		if err := encodeActivePowerElement(encoder, "rtgVNom", *d.RtgVNom); err != nil {
			return err
		}
	}
	if err := encodeTextElement(encoder, "type", strconv.Itoa(int(d.Type))); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "csipaus:doeModesSupported", fmt.Sprintf("%02X", uint8(d.DOEModesSupported))); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func (d *DERCapability) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	decodeDERResourceAttrs(start, &d.Href, &d.PollRate)
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"modesSupported": func(start xml.StartElement) error {
			value, err := parseHexUintElement(decoder, start, 32)
			d.ModesSupported = DERControlType(value)
			return err
		},
		"doeModesSupported": func(start xml.StartElement) error {
			value, err := parseHexUintElement(decoder, start, 8)
			d.DOEModesSupported = DOEControlType(value)
			return err
		},
		"rtgMaxVA": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			if value != nil {
				d.RtgMaxVA = *value
			}
			return err
		},
		"rtgMaxVar": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			if value != nil {
				d.RtgMaxVar = *value
			}
			return err
		},
		"rtgMaxVarNeg": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			d.RtgMaxVarNeg = value
			return err
		},
		"rtgMaxW": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			if value != nil {
				d.RtgMaxW = *value
			}
			return err
		},
		"rtgMinPFOverExcited": func(start xml.StartElement) error {
			value, err := parsePowerFactor(decoder, start)
			d.RtgMinPFOverExcited = value
			return err
		},
		"rtgMinPFUnderExcited": func(start xml.StartElement) error {
			value, err := parsePowerFactor(decoder, start)
			d.RtgMinPFUnderExcited = value
			return err
		},
		"rtgVNom": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			d.RtgVNom = value
			return err
		},
		"type": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				d.Type = DERType(*value)
			}
			return err
		},
	})
}

func (d DERSettings) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "DERSettings"
	start.Attr = []xml.Attr{
		{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace},
		{Name: xml.Name{Local: "xmlns:csipaus"}, Value: CSIPAUSNamespace},
	}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "modesEnabled", fmt.Sprintf("%08X", uint32(d.ModesEnabled))); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "setGradW", strconv.Itoa(d.SetGradW)); err != nil {
		return err
	}
	if d.SetMaxVA != nil {
		if err := encodeActivePowerElement(encoder, "setMaxVA", *d.SetMaxVA); err != nil {
			return err
		}
	}
	if d.SetMaxVar != nil {
		if err := encodeActivePowerElement(encoder, "setMaxVar", *d.SetMaxVar); err != nil {
			return err
		}
	}
	if err := encodeActivePowerElement(encoder, "setMaxW", d.SetMaxW); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "updatedTime", strconv.FormatInt(d.UpdatedTime.Unix(), 10)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "csipaus:doeModesEnabled", fmt.Sprintf("%02X", uint8(d.DOEModesEnabled))); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func (d *DERSettings) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	decodeDERResourceAttrs(start, &d.Href, &d.PollRate)
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"modesEnabled": func(start xml.StartElement) error {
			value, err := parseHexUintElement(decoder, start, 32)
			d.ModesEnabled = DERControlType(value)
			return err
		},
		"doeModesEnabled": func(start xml.StartElement) error {
			value, err := parseHexUintElement(decoder, start, 8)
			d.DOEModesEnabled = DOEControlType(value)
			return err
		},
		"setGradW": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				d.SetGradW = *value
			}
			return err
		},
		"setMaxVA": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			d.SetMaxVA = value
			return err
		},
		"setMaxVar": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			d.SetMaxVar = value
			return err
		},
		"setMaxW": func(start xml.StartElement) error {
			value, err := parseActivePower(decoder, start)
			if value != nil {
				d.SetMaxW = *value
			}
			return err
		},
		"updatedTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			d.UpdatedTime = value
			return err
		},
	})
}

func (d DERStatus) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "DERStatus"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeConnectStatusElement(encoder, "genConnectStatus", d.GenConnectStatus); err != nil {
		return err
	}
	if err := encodeOperationalModeStatusElement(encoder, "operationalModeStatus", d.OperationalModeStatus); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "readingTime", strconv.FormatInt(d.ReadingTime.Unix(), 10)); err != nil {
		return err
	}
	if d.StateOfChargeStatus != nil {
		if err := encodeDateTimeValueElement(encoder, "stateOfChargeStatus", d.StateOfChargeStatus.DateTime, strconv.Itoa(d.StateOfChargeStatus.Value)); err != nil {
			return err
		}
	}
	if d.StorageModeStatus != nil {
		if err := encodeDateTimeValueElement(encoder, "storageModeStatus", d.StorageModeStatus.DateTime, strconv.Itoa(d.StorageModeStatus.Value)); err != nil {
			return err
		}
	}
	if d.StorConnectStatus != nil {
		if err := encodeConnectStatusElement(encoder, "storConnectStatus", *d.StorConnectStatus); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

func (d *DERStatus) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	decodeDERResourceAttrs(start, &d.Href, &d.PollRate)
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"genConnectStatus": func(start xml.StartElement) error {
			value, err := parseConnectStatus(decoder, start)
			if value != nil {
				d.GenConnectStatus = *value
			}
			return err
		},
		"operationalModeStatus": func(start xml.StartElement) error {
			value, err := parseOperationalModeStatus(decoder, start)
			if value != nil {
				d.OperationalModeStatus = *value
			}
			return err
		},
		"readingTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			d.ReadingTime = value
			return err
		},
		"stateOfChargeStatus": func(start xml.StartElement) error {
			value, err := parseStateOfChargeStatus(decoder, start)
			d.StateOfChargeStatus = value
			return err
		},
		"storageModeStatus": func(start xml.StartElement) error {
			value, err := parseStorageModeStatus(decoder, start)
			d.StorageModeStatus = value
			return err
		},
		"storConnectStatus": func(start xml.StartElement) error {
			value, err := parseConnectStatus(decoder, start)
			d.StorConnectStatus = value
			return err
		},
	})
}

func (d DERAvailability) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "DERAvailability"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "readingTime", strconv.FormatInt(d.ReadingTime.Unix(), 10)); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func (d *DERAvailability) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	decodeDERResourceAttrs(start, &d.Href, &d.PollRate)
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"readingTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			d.ReadingTime = value
			return err
		},
	})
}

func encodeActivePowerElement(encoder *xml.Encoder, name string, value ActivePower) error {
	start := xml.StartElement{Name: xml.Name{Local: name}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "multiplier", strconv.Itoa(value.Multiplier)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "value", strconv.FormatInt(value.Value, 10)); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func decodeDERResourceAttrs(start xml.StartElement, href *string, pollRate *int) {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "href":
			if href != nil {
				*href = attr.Value
			}
		case "pollRate":
			if pollRate == nil {
				continue
			}
			value, err := parseIntAttr(attr.Value)
			if err == nil {
				*pollRate = value
			}
		}
	}
}

func parsePowerFactor(decoder *xml.Decoder, start xml.StartElement) (*PowerFactor, error) {
	var raw struct {
		Displacement int `xml:"displacement"`
		Multiplier   int `xml:"multiplier"`
	}
	if err := decoder.DecodeElement(&raw, &start); err != nil {
		return nil, err
	}
	return &PowerFactor{Displacement: raw.Displacement, Multiplier: raw.Multiplier}, nil
}

func parseHexUintElement(decoder *xml.Decoder, start xml.StartElement, bitSize int) (uint64, error) {
	var text string
	if err := decoder.DecodeElement(&text, &start); err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(text), 16, bitSize)
}

func parseConnectStatus(decoder *xml.Decoder, start xml.StartElement) (*ConnectStatus, error) {
	var out ConnectStatus
	if err := decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"dateTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			out.DateTime = value
			return err
		},
		"value": func(start xml.StartElement) error {
			value, err := parseHexUintElement(decoder, start, 8)
			out.Value = ConnectStatusValue(value)
			return err
		},
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func parseOperationalModeStatus(decoder *xml.Decoder, start xml.StartElement) (*OperationalModeStatus, error) {
	var out OperationalModeStatus
	if err := decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"dateTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			out.DateTime = value
			return err
		},
		"value": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				out.Value = OperationalModeStatusValue(*value)
			}
			return err
		},
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func parseStateOfChargeStatus(decoder *xml.Decoder, start xml.StartElement) (*StateOfChargeStatus, error) {
	var out StateOfChargeStatus
	if err := decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"dateTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			out.DateTime = value
			return err
		},
		"value": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				out.Value = *value
			}
			return err
		},
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func parseStorageModeStatus(decoder *xml.Decoder, start xml.StartElement) (*StorageModeStatus, error) {
	var out StorageModeStatus
	if err := decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"dateTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			out.DateTime = value
			return err
		},
		"value": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				out.Value = *value
			}
			return err
		},
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

func encodePowerFactorElement(encoder *xml.Encoder, name string, value PowerFactor) error {
	start := xml.StartElement{Name: xml.Name{Local: name}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "displacement", strconv.Itoa(value.Displacement)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "multiplier", strconv.Itoa(value.Multiplier)); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func encodeConnectStatusElement(encoder *xml.Encoder, name string, value ConnectStatus) error {
	return encodeDateTimeValueElement(encoder, name, value.DateTime, fmt.Sprintf("%02X", uint8(value.Value)))
}

func encodeOperationalModeStatusElement(encoder *xml.Encoder, name string, value OperationalModeStatus) error {
	return encodeDateTimeValueElement(encoder, name, value.DateTime, strconv.Itoa(int(value.Value)))
}

func encodeDateTimeValueElement(encoder *xml.Encoder, name string, dateTime time.Time, value string) error {
	start := xml.StartElement{Name: xml.Name{Local: name}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "dateTime", strconv.FormatInt(dateTime.Unix(), 10)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "value", value); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func encodeTextElement(encoder *xml.Encoder, name string, value string) error {
	return encoder.EncodeElement(value, xml.StartElement{Name: xml.Name{Local: name}})
}
