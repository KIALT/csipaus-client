package models

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type DefaultDERControl struct {
	XMLName        xml.Name       `xml:"DefaultDERControl"`
	Href           string         `xml:"href,attr"`
	MRID           string         `xml:"mRID"`
	Description    string         `xml:"description"`
	Version        *int           `xml:"version"`
	SetGradW       *int           `xml:"setGradW"`
	SetSoftGradW   *int           `xml:"setSoftGradW"`
	DERControlBase DERControlBase `xml:"DERControlBase"`
}

type DERControlList struct {
	XMLName     xml.Name     `xml:"DERControlList"`
	Href        string       `xml:"href,attr"`
	All         int          `xml:"all,attr"`
	Results     int          `xml:"results,attr"`
	DERControls []DERControl `xml:"DERControl"`
}

func (l DERControlList) GetAll() int {
	return l.All
}

func (l DERControlList) GetResults() int {
	return l.Results
}

type DERControl struct {
	Href              string           `xml:"href,attr"`
	ReplyToHref       string           `xml:"replyTo,attr"`
	ResponseRequired  ResponseRequired `xml:"responseRequired,attr"`
	MRID              string           `xml:"mRID"`
	Description       string           `xml:"description"`
	CreationTime      time.Time
	EventStatus       EventStatus    `xml:"EventStatus"`
	Interval          Interval       `xml:"interval"`
	RandomizeStart    *int           `xml:"randomizeStart"`
	RandomizeDuration *int           `xml:"randomizeDuration"`
	DERControlBase    DERControlBase `xml:"DERControlBase"`
}

type ResponseRequired uint8

const (
	ResponseRequiredMessageReceived ResponseRequired = 1 << 0
	ResponseRequiredSpecific        ResponseRequired = 1 << 1
	ResponseRequiredEndUser         ResponseRequired = 1 << 2
)

func (r ResponseRequired) Has(flag ResponseRequired) bool {
	return r&flag != 0
}

func (r *ResponseRequired) UnmarshalXMLAttr(attr xml.Attr) error {
	value := strings.TrimSpace(attr.Value)
	if value == "" {
		*r = 0
		return nil
	}
	parsed, err := strconv.ParseUint(value, 16, 8)
	if err != nil {
		return fmt.Errorf("parse responseRequired %q: %w", attr.Value, err)
	}
	*r = ResponseRequired(parsed)
	return nil
}

func (r ResponseRequired) MarshalXMLAttr(name xml.Name) (xml.Attr, error) {
	return xml.Attr{Name: name, Value: fmt.Sprintf("%02X", uint8(r))}, nil
}

func (d *DERControl) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	type alias DERControl
	var raw struct {
		*alias
		CreationTime int64 `xml:"creationTime"`
	}
	raw.alias = (*alias)(d)
	if err := decoder.DecodeElement(&raw, &start); err != nil {
		return err
	}
	d.CreationTime = time.Unix(raw.CreationTime, 0).UTC()
	return nil
}

func (d DERControl) End() time.Time {
	return d.Interval.End()
}

func (d DERControl) ActiveAt(now time.Time) bool {
	return !now.Before(d.Interval.Start) && now.Before(d.Interval.End())
}

func (d DERControl) CancelledOrSuperseded() bool {
	return d.EventStatus.CurrentStatus == CurrentStatusCancelled ||
		d.EventStatus.CurrentStatus == CurrentStatusCancelledWithRandomization ||
		d.EventStatus.CurrentStatus == CurrentStatusSuperseded
}

type EventStatus struct {
	CurrentStatus             string
	DateTime                  time.Time
	PotentiallySuperseded     bool
	PotentiallySupersededTime *time.Time
	Reason                    string
}

const (
	CurrentStatusScheduled                  = "0"
	CurrentStatusActive                     = "1"
	CurrentStatusCancelled                  = "2"
	CurrentStatusCancelledWithRandomization = "3"
	CurrentStatusSuperseded                 = "4"
)

func (e *EventStatus) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"currentStatus": func(start xml.StartElement) error {
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			e.CurrentStatus = value
			return nil
		},
		"dateTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			e.DateTime = value
			return err
		},
		"potentiallySuperseded": func(start xml.StartElement) error {
			value, err := parseBoolElement(decoder, start)
			if value != nil {
				e.PotentiallySuperseded = *value
			}
			return err
		},
		"potentiallySupersededTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			e.PotentiallySupersededTime = &value
			return err
		},
		"reason": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.Reason, &start)
		},
	})
}

type DERControlBase struct {
	RampTms       *int
	OpModExpLimW  *ActivePower
	OpModImpLimW  *ActivePower
	OpModGenLimW  *ActivePower
	OpModLoadLimW *ActivePower
	OpModConnect  *bool
	OpModEnergize *bool
}

func (d *DERControlBase) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"rampTms": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace); err != nil {
				return err
			}
			value, err := parseIntElement(decoder, start)
			d.RampTms = value
			return err
		},
		"opModExpLimW": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace, CSIPAUSNamespace); err != nil {
				return err
			}
			value, err := parseActivePower(decoder, start)
			d.OpModExpLimW = value
			return err
		},
		"opModImpLimW": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace, CSIPAUSNamespace); err != nil {
				return err
			}
			value, err := parseActivePower(decoder, start)
			d.OpModImpLimW = value
			return err
		},
		"opModGenLimW": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace, CSIPAUSNamespace); err != nil {
				return err
			}
			value, err := parseActivePower(decoder, start)
			d.OpModGenLimW = value
			return err
		},
		"opModLoadLimW": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace, CSIPAUSNamespace); err != nil {
				return err
			}
			value, err := parseActivePower(decoder, start)
			d.OpModLoadLimW = value
			return err
		},
		"opModConnect": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace); err != nil {
				return err
			}
			value, err := parseBoolElement(decoder, start)
			d.OpModConnect = value
			return err
		},
		"opModEnergize": func(start xml.StartElement) error {
			if err := requireNamespace(start, SEP2Namespace); err != nil {
				return err
			}
			value, err := parseBoolElement(decoder, start)
			d.OpModEnergize = value
			return err
		},
	})
}
