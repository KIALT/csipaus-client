package models

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"time"
)

type RoleFlagsType uint16

const (
	RoleFlagsIsMirror                   RoleFlagsType = 1 << 0
	RoleFlagsIsPremisesAggregationPoint RoleFlagsType = 1 << 1
	RoleFlagsIsDER                      RoleFlagsType = 1 << 3
	RoleFlagsIsRevenueQuality           RoleFlagsType = 1 << 4
	RoleFlagsIsDC                       RoleFlagsType = 1 << 5
	RoleFlagsIsSubmeter                 RoleFlagsType = 1 << 6
)

type MirrorUsagePoint struct {
	Href                string `xml:"href,attr"`
	MRID                string
	Description         string
	Version             *int
	RoleFlags           RoleFlagsType
	ServiceCategoryKind ServiceKind
	Status              UsagePointBaseStatus
	DeviceLFDI          string
	PostRate            int
	MirrorMeterReadings []MirrorMeterReading
}

type MirrorUsagePointList struct {
	XMLName           xml.Name           `xml:"MirrorUsagePointList"`
	Href              string             `xml:"href,attr"`
	All               int                `xml:"all,attr"`
	Results           int                `xml:"results,attr"`
	PollRate          int                `xml:"pollRate,attr"`
	MirrorUsagePoints []MirrorUsagePoint `xml:"MirrorUsagePoint"`
}

func (l MirrorUsagePointList) GetAll() int {
	return l.All
}

func (l MirrorUsagePointList) GetResults() int {
	return l.Results
}

type MirrorMeterReading struct {
	MRID           string
	Description    string
	Version        string
	LastUpdateTime *time.Time
	NextUpdateTime *time.Time
	Reading        *Reading
	ReadingType    *ReadingType
}

type ReadingType struct {
	Commodity            string
	Kind                 string
	DataQualifier        string
	FlowDirection        string
	Phase                string
	PowerOfTenMultiplier int
	IntervalLength       *int
	UOM                  string
}

type Reading struct {
	TimePeriod   *DateTimeInterval
	QualityFlags *uint16
	Value        int
}

type DateTimeInterval struct {
	Start    time.Time
	Duration int
}

func (m *MirrorUsagePoint) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	base := UsagePointBase{}
	decodeUsagePointBaseAttrs(start, &base)
	if err := decodeUsagePointBaseChildren(decoder, &base, map[string]func(xml.StartElement) error{
		"deviceLFDI": func(start xml.StartElement) error {
			return decoder.DecodeElement(&m.DeviceLFDI, &start)
		},
		"postRate": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				m.PostRate = *value
			}
			return err
		},
		"MirrorMeterReading": func(start xml.StartElement) error {
			var reading MirrorMeterReading
			if err := decoder.DecodeElement(&reading, &start); err != nil {
				return err
			}
			m.MirrorMeterReadings = append(m.MirrorMeterReadings, reading)
			return nil
		},
	}); err != nil {
		return err
	}
	m.SetUsagePointBase(base)
	return nil
}

func (m MirrorUsagePoint) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "MirrorUsagePoint"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	if m.Href != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "href"}, Value: m.Href})
	}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeUsagePointBaseFields(encoder, m.UsagePointBase()); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "deviceLFDI", m.DeviceLFDI); err != nil {
		return err
	}
	for _, reading := range m.MirrorMeterReadings {
		if err := encoder.EncodeElement(reading, xml.StartElement{Name: xml.Name{Local: "MirrorMeterReading"}}); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

func (m MirrorUsagePoint) UsagePointBase() UsagePointBase {
	return UsagePointBase{
		Href:                m.Href,
		MRID:                m.MRID,
		Description:         m.Description,
		Version:             cloneInt(m.Version),
		RoleFlags:           m.RoleFlags,
		ServiceCategoryKind: m.ServiceCategoryKind,
		Status:              m.Status,
	}
}

func (m *MirrorUsagePoint) SetUsagePointBase(base UsagePointBase) {
	m.Href = base.Href
	m.MRID = base.MRID
	m.Description = base.Description
	m.Version = cloneInt(base.Version)
	m.RoleFlags = base.RoleFlags
	m.ServiceCategoryKind = base.ServiceCategoryKind
	m.Status = base.Status
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}

func (m *MirrorMeterReading) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"mRID": func(start xml.StartElement) error { return decoder.DecodeElement(&m.MRID, &start) },
		"description": func(start xml.StartElement) error {
			return decoder.DecodeElement(&m.Description, &start)
		},
	})
}

func (m MirrorMeterReading) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "mRID", m.MRID); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "description", m.Description); err != nil {
		return err
	}
	if m.Version != "" {
		if err := encodeTextElement(encoder, "version", m.Version); err != nil {
			return err
		}
	}
	if m.LastUpdateTime != nil {
		if err := encodeTextElement(encoder, "lastUpdateTime", strconv.FormatInt(m.LastUpdateTime.Unix(), 10)); err != nil {
			return err
		}
	}
	if m.NextUpdateTime != nil {
		if err := encodeTextElement(encoder, "nextUpdateTime", strconv.FormatInt(m.NextUpdateTime.Unix(), 10)); err != nil {
			return err
		}
	}
	if m.Reading != nil {
		if err := encoder.EncodeElement(*m.Reading, xml.StartElement{Name: xml.Name{Local: "Reading"}}); err != nil {
			return err
		}
	}
	if m.ReadingType != nil {
		if err := encoder.EncodeElement(*m.ReadingType, xml.StartElement{Name: xml.Name{Local: "ReadingType"}}); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

func (m MirrorMeterReading) MarshalXMLRoot(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "MirrorMeterReading"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	return m.MarshalXML(encoder, start)
}

func (r ReadingType) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	fields := []struct{ name, value string }{
		{"commodity", r.Commodity},
		{"dataQualifier", r.DataQualifier},
		{"flowDirection", r.FlowDirection},
		{"kind", r.Kind},
	}
	for _, field := range fields {
		if field.value != "" {
			if err := encodeTextElement(encoder, field.name, field.value); err != nil {
				return err
			}
		}
	}
	if r.IntervalLength != nil {
		if err := encodeTextElement(encoder, "intervalLength", strconv.Itoa(*r.IntervalLength)); err != nil {
			return err
		}
	}
	if r.Phase != "" && r.Phase != "0" {
		if err := encodeTextElement(encoder, "phase", r.Phase); err != nil {
			return err
		}
	}
	if err := encodeTextElement(encoder, "powerOfTenMultiplier", strconv.Itoa(r.PowerOfTenMultiplier)); err != nil {
		return err
	}
	if r.UOM != "" {
		if err := encodeTextElement(encoder, "uom", r.UOM); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

func (r Reading) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if r.QualityFlags != nil {
		if err := encodeTextElement(encoder, "qualityFlags", fmt.Sprintf("%04X", *r.QualityFlags)); err != nil {
			return err
		}
	}
	if r.TimePeriod != nil {
		if err := encoder.EncodeElement(*r.TimePeriod, xml.StartElement{Name: xml.Name{Local: "timePeriod"}}); err != nil {
			return err
		}
	}
	if err := encodeTextElement(encoder, "value", strconv.Itoa(r.Value)); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func (d DateTimeInterval) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "duration", strconv.Itoa(d.Duration)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "start", strconv.FormatInt(d.Start.Unix(), 10)); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

type MirrorMeterReadingDocument struct {
	MirrorMeterReading
}

func (m MirrorMeterReadingDocument) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "MirrorMeterReading"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	return m.MirrorMeterReading.MarshalXML(encoder, start)
}
