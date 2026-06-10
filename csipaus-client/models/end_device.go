package models

import (
	"encoding/xml"
	"strconv"
	"time"
)

type EndDeviceList struct {
	XMLName    xml.Name    `xml:"EndDeviceList"`
	Href       string      `xml:"href,attr"`
	All        int         `xml:"all,attr"`
	Results    int         `xml:"results,attr"`
	EndDevices []EndDevice `xml:"EndDevice"`
}

func (l EndDeviceList) GetAll() int {
	return l.All
}

func (l EndDeviceList) GetResults() int {
	return l.Results
}

type EndDevice struct {
	Href                           string `xml:"href,attr"`
	LFDI                           string `xml:"-"`
	SFDI                           string `xml:"-"`
	ChangedTime                    time.Time
	Enabled                        bool     `xml:"-"`
	DERListLink                    ListLink `xml:"-"`
	RegistrationLink               Link     `xml:"-"`
	FunctionSetAssignmentsListLink ListLink `xml:"FunctionSetAssignmentsListLink"`
	ConnectionPointLink            Link     `xml:"-"`
}

func NewEndDevice(lfdi, sfdi string, changedTime time.Time, enabled bool) EndDevice {
	return EndDevice{
		LFDI:        lfdi,
		SFDI:        sfdi,
		ChangedTime: changedTime.UTC(),
		Enabled:     enabled,
	}
}

func (e *EndDevice) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	e.Href = ""
	for _, attr := range start.Attr {
		if attr.Name.Local == "href" {
			e.Href = attr.Value
			break
		}
	}
	e.Enabled = true
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"LFDI": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.LFDI, &start)
		},
		"lFDI": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.LFDI, &start)
		},
		"SFDI": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.SFDI, &start)
		},
		"sFDI": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.SFDI, &start)
		},
		"changedTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			e.ChangedTime = value
			return err
		},
		"enabled": func(start xml.StartElement) error {
			value, err := parseBoolElement(decoder, start)
			if value != nil {
				e.Enabled = *value
			}
			return err
		},
		"DERListLink": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.DERListLink, &start)
		},
		"RegistrationLink": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.RegistrationLink, &start)
		},
		"FunctionSetAssignmentsListLink": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.FunctionSetAssignmentsListLink, &start)
		},
		"ConnectionPointLink": func(start xml.StartElement) error {
			return decoder.DecodeElement(&e.ConnectionPointLink, &start)
		},
	})
}

func (e EndDevice) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "EndDevice"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encoder.EncodeElement(e.LFDI, xml.StartElement{Name: xml.Name{Local: "lFDI"}}); err != nil {
		return err
	}
	if err := encoder.EncodeElement(e.SFDI, xml.StartElement{Name: xml.Name{Local: "sFDI"}}); err != nil {
		return err
	}
	if !e.ChangedTime.IsZero() {
		changedTime := strconv.FormatInt(e.ChangedTime.Unix(), 10)
		if err := encoder.EncodeElement(changedTime, xml.StartElement{Name: xml.Name{Local: "changedTime"}}); err != nil {
			return err
		}
	}
	if err := encoder.EncodeElement(formatSEPBool(e.Enabled), xml.StartElement{Name: xml.Name{Local: "enabled"}}); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}
