package models

import "encoding/xml"

type ConnectionPoint struct {
	ConnectionPointID string
}

func NewConnectionPoint(connectionPointID string) ConnectionPoint {
	return ConnectionPoint{ConnectionPointID: connectionPointID}
}

func (c *ConnectionPoint) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	return decodeChildren(decoder, map[string]func(xml.StartElement) error{
		"connectionPointId": func(start xml.StartElement) error {
			return decoder.DecodeElement(&c.ConnectionPointID, &start)
		},
	})
}

func (c ConnectionPoint) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "csipaus:ConnectionPoint"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns:csipaus"}, Value: CSIPAUSNamespace}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	element := xml.StartElement{Name: xml.Name{Local: "csipaus:connectionPointId"}}
	if err := encoder.EncodeElement(c.ConnectionPointID, element); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}
