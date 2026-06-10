package models

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

type ServiceKind string

const (
	ServiceKindElectricity ServiceKind = "0"
	ServiceKindGas         ServiceKind = "1"
	ServiceKindWater       ServiceKind = "2"
	ServiceKindTime        ServiceKind = "3"
	ServiceKindPressure    ServiceKind = "4"
	ServiceKindHeat        ServiceKind = "5"
	ServiceKindCooling     ServiceKind = "6"
)

type UsagePointBaseStatus string

const (
	UsagePointBaseStatusOff UsagePointBaseStatus = "0"
	UsagePointBaseStatusOn  UsagePointBaseStatus = "1"
)

type UsagePointBase struct {
	Href                string
	MRID                string
	Description         string
	Version             *int
	RoleFlags           RoleFlagsType
	ServiceCategoryKind ServiceKind
	Status              UsagePointBaseStatus
}

func (u *UsagePointBase) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	decodeUsagePointBaseAttrs(start, u)
	return decodeUsagePointBaseChildren(decoder, u, nil)
}

func (u UsagePointBase) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if start.Name.Local == "" || start.Name.Local == "UsagePointBase" {
		start.Name.Local = "UsagePointBase"
		start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	}
	if u.Href != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "href"}, Value: u.Href})
	}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if err := encodeUsagePointBaseFields(encoder, u); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func decodeUsagePointBaseAttrs(start xml.StartElement, base *UsagePointBase) {
	for _, attr := range start.Attr {
		if attr.Name.Local == "href" {
			base.Href = attr.Value
		}
	}
}

func decodeUsagePointBaseChildren(decoder *xml.Decoder, base *UsagePointBase, extra map[string]func(xml.StartElement) error) error {
	handlers := map[string]func(xml.StartElement) error{
		"mRID":        func(start xml.StartElement) error { return decoder.DecodeElement(&base.MRID, &start) },
		"description": func(start xml.StartElement) error { return decoder.DecodeElement(&base.Description, &start) },
		"version": func(start xml.StartElement) error {
			value, err := parseIntElement(decoder, start)
			base.Version = value
			return err
		},
		"roleFlags": func(start xml.StartElement) error {
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			parsed, err := parseRoleFlags(value)
			if err != nil {
				return err
			}
			base.RoleFlags = parsed
			return nil
		},
		"serviceCategoryKind": func(start xml.StartElement) error {
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			base.ServiceCategoryKind = ServiceKind(strings.TrimSpace(value))
			return nil
		},
		"status": func(start xml.StartElement) error {
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			base.Status = UsagePointBaseStatus(strings.TrimSpace(value))
			return nil
		},
	}
	for name, handler := range extra {
		handlers[name] = handler
	}
	return decodeChildren(decoder, handlers)
}

func encodeUsagePointBaseFields(encoder *xml.Encoder, base UsagePointBase) error {
	if err := encodeTextElement(encoder, "mRID", base.MRID); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "description", base.Description); err != nil {
		return err
	}
	if base.Version != nil {
		if err := encodeTextElement(encoder, "version", strconv.Itoa(*base.Version)); err != nil {
			return err
		}
	}
	if err := encodeTextElement(encoder, "roleFlags", formatRoleFlags(base.RoleFlags)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "serviceCategoryKind", string(base.ServiceCategoryKind)); err != nil {
		return err
	}
	if err := encodeTextElement(encoder, "status", string(base.Status)); err != nil {
		return err
	}
	return nil
}

func parseRoleFlags(value string) (RoleFlagsType, error) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 16, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid roleFlags %q: %w", value, err)
	}
	return RoleFlagsType(parsed), nil
}

func formatRoleFlags(value RoleFlagsType) string {
	return fmt.Sprintf("%02X", uint16(value))
}
