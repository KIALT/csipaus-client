package models

import (
	"encoding/xml"
	"time"
)

type Time struct {
	Href         string `xml:"href,attr"`
	PollRate     int    `xml:"pollRate,attr"`
	CurrentTime  time.Time
	DSTEndTime   time.Time
	DSTOffset    int
	DSTStartTime time.Time
	LocalTime    *time.Time
	Quality      string
	TZOffset     int
}

func (t *Time) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "href":
			t.Href = attr.Value
		case "pollRate":
			value, err := parseIntAttr(attr.Value)
			if err != nil {
				return err
			}
			t.PollRate = value
		}
	}
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"currentTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			t.CurrentTime = value
			return err
		},
		"dstEndTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			t.DSTEndTime = value
			return err
		},
		"dstOffset": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				t.DSTOffset = *value
			}
			return err
		},
		"dstStartTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			t.DSTStartTime = value
			return err
		},
		"localTime": func(start xml.StartElement) error {
			value, err := parseTimeElement(decoder, start)
			t.LocalTime = &value
			return err
		},
		"quality": func(start xml.StartElement) error {
			return decoder.DecodeElement(&t.Quality, &start)
		},
		"tzOffset": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			if value != nil {
				t.TZOffset = *value
			}
			return err
		},
	})
}
