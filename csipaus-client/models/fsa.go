package models

import "encoding/xml"

type FunctionSetAssignmentsList struct {
	XMLName                xml.Name                 `xml:"FunctionSetAssignmentsList"`
	Href                   string                   `xml:"href,attr"`
	All                    int                      `xml:"all,attr"`
	Results                int                      `xml:"results,attr"`
	FunctionSetAssignments []FunctionSetAssignments `xml:"FunctionSetAssignments"`
}

func (l FunctionSetAssignmentsList) GetAll() int {
	return l.All
}

func (l FunctionSetAssignmentsList) GetResults() int {
	return l.Results
}

type FunctionSetAssignments struct {
	Href                string   `xml:"href,attr"`
	Subscribable        int      `xml:"subscribable,attr"`
	MRID                string   `xml:"mRID"`
	Description         string   `xml:"description"`
	Version             int      `xml:"version"`
	DERProgramListLink  ListLink `xml:"DERProgramListLink"`
	ResponseSetListLink ListLink `xml:"ResponseSetListLink"`
	TimeLink            Link     `xml:"TimeLink"`
}
