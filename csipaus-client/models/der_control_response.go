package models

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"time"
)

type ResponseStatus int

const (
	ResponseStatusEventReceived                     ResponseStatus = 1
	ResponseStatusEventStarted                      ResponseStatus = 2
	ResponseStatusEventCompleted                    ResponseStatus = 3
	ResponseStatusEventOptOut                       ResponseStatus = 4
	ResponseStatusEventOptIn                        ResponseStatus = 5
	ResponseStatusEventCancelled                    ResponseStatus = 6
	ResponseStatusEventSuperseded                   ResponseStatus = 7
	ResponseStatusEventPartialOptOut                ResponseStatus = 8
	ResponseStatusEventPartialOptIn                 ResponseStatus = 9
	ResponseStatusEventCompletedNoUserParticipation ResponseStatus = 10
	ResponseStatusEventAcknowledge                  ResponseStatus = 11
	ResponseStatusEventNoDisplay                    ResponseStatus = 12
	ResponseStatusEventAbortedServer                ResponseStatus = 13
	ResponseStatusEventAbortedProgram               ResponseStatus = 14
	ResponseStatusEventNotApplicable                ResponseStatus = 252
	ResponseStatusEventInvalid                      ResponseStatus = 253
	ResponseStatusEventExpired                      ResponseStatus = 254
)

type DERControlResponse struct {
	Href            string
	CreatedDateTime time.Time
	EndDeviceLFDI   string
	Status          ResponseStatus
	Subject         string
}

type Response struct {
	Href            string
	CreatedDateTime time.Time
	EndDeviceLFDI   string
	Status          ResponseStatus
	Subject         string
}

type responseXML struct {
	CreatedDateTime int64  `xml:"createdDateTime"`
	EndDeviceLFDI   string `xml:"endDeviceLFDI"`
	Status          int    `xml:"status"`
	Subject         string `xml:"subject"`
}

func NewDERControlResponse(createdDateTime time.Time, endDeviceLFDI string, status ResponseStatus, subject string) DERControlResponse {
	return DERControlResponse{
		CreatedDateTime: createdDateTime.UTC(),
		EndDeviceLFDI:   endDeviceLFDI,
		Status:          status,
		Subject:         subject,
	}
}

func (r *Response) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	fields, err := decodeResponseFields(decoder, start, "Response")
	if err != nil {
		return err
	}
	r.Href = fields.Href
	r.CreatedDateTime = fields.CreatedDateTime
	r.EndDeviceLFDI = fields.EndDeviceLFDI
	r.Status = fields.Status
	r.Subject = fields.Subject
	return nil
}

func (d *DERControlResponse) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	fields, err := decodeResponseFields(decoder, start, "DERControlResponse")
	if err != nil {
		return err
	}
	d.Href = fields.Href
	d.CreatedDateTime = fields.CreatedDateTime
	d.EndDeviceLFDI = fields.EndDeviceLFDI
	d.Status = fields.Status
	d.Subject = fields.Subject
	return nil
}

func (d DERControlResponse) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "DERControlResponse"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: SEP2Namespace}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	createdDateTime := strconv.FormatInt(d.CreatedDateTime.Unix(), 10)
	if err := encoder.EncodeElement(createdDateTime, xml.StartElement{Name: xml.Name{Local: "createdDateTime"}}); err != nil {
		return err
	}
	if err := encoder.EncodeElement(d.EndDeviceLFDI, xml.StartElement{Name: xml.Name{Local: "endDeviceLFDI"}}); err != nil {
		return err
	}
	if err := encoder.EncodeElement(strconv.Itoa(int(d.Status)), xml.StartElement{Name: xml.Name{Local: "status"}}); err != nil {
		return err
	}
	if err := encoder.EncodeElement(d.Subject, xml.StartElement{Name: xml.Name{Local: "subject"}}); err != nil {
		return err
	}
	return encoder.EncodeToken(start.End())
}

func decodeResponseFields(decoder *xml.Decoder, start xml.StartElement, resourceName string) (Response, error) {
	if err := requireNamespace(start, SEP2Namespace, ""); err != nil {
		return Response{}, err
	}
	var raw responseXML
	if err := decoder.DecodeElement(&raw, &start); err != nil {
		return Response{}, err
	}
	if raw.Status < 0 {
		return Response{}, fmt.Errorf("invalid %s status %d", resourceName, raw.Status)
	}
	return Response{
		Href:            xmlAttr(start.Attr, "href"),
		CreatedDateTime: time.Unix(raw.CreatedDateTime, 0).UTC(),
		EndDeviceLFDI:   raw.EndDeviceLFDI,
		Status:          ResponseStatus(raw.Status),
		Subject:         raw.Subject,
	}, nil
}

func xmlAttr(attrs []xml.Attr, local string) string {
	for _, attr := range attrs {
		if attr.Name.Local == local {
			return attr.Value
		}
	}
	return ""
}
