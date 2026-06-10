package models

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	SEP2Namespace    = "urn:ieee:std:2030.5:ns"
	CSIPAUSNamespace = "https://csipaus.org/ns"
)

type Link struct {
	Href string `xml:"href,attr"`
}

type ListLink struct {
	Href         string `xml:"href,attr"`
	All          int    `xml:"all,attr"`
	Results      int    `xml:"results,attr"`
	Subscribable int    `xml:"subscribable,attr"`
}

type Interval struct {
	Start    time.Time
	Duration time.Duration
}

type intervalXML struct {
	Start    int64 `xml:"start"`
	Duration int64 `xml:"duration"`
}

func (i *Interval) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	var raw intervalXML
	if err := decoder.DecodeElement(&raw, &start); err != nil {
		return err
	}
	i.Start = time.Unix(raw.Start, 0).UTC()
	i.Duration = time.Duration(raw.Duration) * time.Second
	return nil
}

func (i Interval) End() time.Time {
	return i.Start.Add(i.Duration)
}

type ActivePower struct {
	Multiplier int
	Value      int64
}

func (a ActivePower) Watts() float64 {
	return float64(a.Value) * math.Pow10(a.Multiplier)
}

func parseActivePower(decoder *xml.Decoder, start xml.StartElement) (*ActivePower, error) {
	var raw struct {
		Multiplier int   `xml:"multiplier"`
		Value      int64 `xml:"value"`
	}
	if err := decoder.DecodeElement(&raw, &start); err != nil {
		return nil, err
	}
	return &ActivePower{Multiplier: raw.Multiplier, Value: raw.Value}, nil
}

func parseBoolElement(decoder *xml.Decoder, start xml.StartElement) (*bool, error) {
	var text string
	if err := decoder.DecodeElement(&text, &start); err != nil {
		return nil, err
	}
	value, err := strconv.ParseBool(strings.TrimSpace(text))
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func formatSEPBool(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func parseIntElement(decoder *xml.Decoder, start xml.StartElement) (*int, error) {
	var text string
	if err := decoder.DecodeElement(&text, &start); err != nil {
		return nil, err
	}
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func parseIntAttr(value string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(value))
}

func parseTimeElement(decoder *xml.Decoder, start xml.StartElement) (time.Time, error) {
	var text string
	if err := decoder.DecodeElement(&text, &start); err != nil {
		return time.Time{}, err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(seconds, 0).UTC(), nil
}

func skipElement(decoder *xml.Decoder, start xml.StartElement) error {
	return decoder.Skip()
}

func requireNamespace(start xml.StartElement, allowed ...string) error {
	for _, ns := range allowed {
		if start.Name.Space == ns {
			return nil
		}
	}
	return fmt.Errorf("unexpected namespace %q for <%s>", start.Name.Space, start.Name.Local)
}

func decodeChildren(decoder *xml.Decoder, handlers map[string]func(xml.StartElement) error) error {
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if handle := handlers[token.Name.Local]; handle != nil {
				if err := handle(token); err != nil {
					return err
				}
			} else if err := skipElement(decoder, token); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}
