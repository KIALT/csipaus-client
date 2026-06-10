package models

import "encoding/xml"

type DeviceCapability struct {
	XMLName              xml.Name `xml:"DeviceCapability"`
	Href                 string   `xml:"href,attr"`
	PollRate             int      `xml:"pollRate,attr"`
	TimeLink             Link     `xml:"TimeLink"`
	EndDeviceListLink    ListLink `xml:"EndDeviceListLink"`
	MirrorUsagePointLink ListLink `xml:"MirrorUsagePointListLink"`
}
