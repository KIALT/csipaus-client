package models

import "encoding/xml"

type DERProgramList struct {
	XMLName     xml.Name     `xml:"DERProgramList"`
	Href        string       `xml:"href,attr"`
	All         int          `xml:"all,attr"`
	Results     int          `xml:"results,attr"`
	DERPrograms []DERProgram `xml:"DERProgram"`
}

func (l DERProgramList) GetAll() int {
	return l.All
}

func (l DERProgramList) GetResults() int {
	return l.Results
}

type DERProgram struct {
	Href                  string   `xml:"href,attr"`
	MRID                  string   `xml:"mRID"`
	Description           string   `xml:"description"`
	Primacy               int      `xml:"primacy"`
	DefaultDERControlLink Link     `xml:"DefaultDERControlLink"`
	DERControlListLink    ListLink `xml:"DERControlListLink"`
}
