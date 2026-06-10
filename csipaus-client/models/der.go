package models

import "encoding/xml"

type DERList struct {
	XMLName  xml.Name `xml:"DERList"`
	Href     string   `xml:"href,attr"`
	All      int      `xml:"all,attr"`
	Results  int      `xml:"results,attr"`
	PollRate int      `xml:"pollRate,attr"`
	DERs     []DER    `xml:"DER"`
}

func (l DERList) GetAll() int {
	return l.All
}

func (l DERList) GetResults() int {
	return l.Results
}

type DER struct {
	Href                string `xml:"href,attr"`
	DERAvailabilityLink Link   `xml:"DERAvailabilityLink"`
	DERCapabilityLink   Link   `xml:"DERCapabilityLink"`
	DERSettingsLink     Link   `xml:"DERSettingsLink"`
	DERStatusLink       Link   `xml:"DERStatusLink"`
}
