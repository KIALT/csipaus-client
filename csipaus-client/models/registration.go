package models

import (
	"encoding/xml"
	"time"
)

type Registration struct {
	Href               string `xml:"href,attr"`
	PollRate           int    `xml:"pollRate,attr"`
	DateTimeRegistered time.Time
	PIN                int
}

func (r *Registration) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "href":
			r.Href = attr.Value
		case "pollRate":
			value, err := parseIntAttr(attr.Value)
			if err != nil {
				return err
			}
			r.PollRate = value
		}
	}
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"dateTimeRegistered": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			r.DateTimeRegistered = value
			return err
		},
		"pIN": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				r.PIN = *value
			}
			return err
		},
	})
}
