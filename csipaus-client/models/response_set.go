package models

import "encoding/xml"

type ResponseSetList struct {
	XMLName      xml.Name      `xml:"ResponseSetList"`
	Href         string        `xml:"href,attr"`
	All          int           `xml:"all,attr"`
	Results      int           `xml:"results,attr"`
	Subscribable int           `xml:"subscribable,attr"`
	ResponseSets []ResponseSet `xml:"ResponseSet"`
}

func (l ResponseSetList) GetAll() int {
	return l.All
}

func (l ResponseSetList) GetResults() int {
	return l.Results
}

type ResponseSet struct {
	Href             string   `xml:"href,attr"`
	Subscribable     int      `xml:"subscribable,attr"`
	MRID             string   `xml:"mRID"`
	Description      string   `xml:"description"`
	Version          int      `xml:"version"`
	ResponseListLink ListLink `xml:"ResponseListLink"`
}

type ResponseList struct {
	XMLName             xml.Name             `xml:"ResponseList"`
	Href                string               `xml:"href,attr"`
	All                 int                  `xml:"all,attr"`
	Results             int                  `xml:"results,attr"`
	Subscribable        int                  `xml:"subscribable,attr"`
	Responses           []Response           `xml:"Response"`
	DERControlResponses []DERControlResponse `xml:"DERControlResponse"`
}

func (l ResponseList) GetAll() int {
	return l.All
}

func (l ResponseList) GetResults() int {
	return l.Results
}
