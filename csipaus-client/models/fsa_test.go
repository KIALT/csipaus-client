package models

import (
	"encoding/xml"
	"os"
	"testing"
)

func TestParseFunctionSetAssignmentsFixtureLinks(t *testing.T) {
	body, err := os.ReadFile("../../tests/sep2/mocks/getEdev__EQLDEV3_fsa.xml")
	if err != nil {
		t.Fatal(err)
	}
	var list FunctionSetAssignmentsList
	if err := xml.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if list.Href != "/api/v2/edev/_EQLDEV3/fsa" || list.All != 2 || list.Results != 2 {
		t.Fatalf("list = %#v", list)
	}
	if len(list.FunctionSetAssignments) != 2 {
		t.Fatalf("FSA length = %d", len(list.FunctionSetAssignments))
	}
	fsa := list.FunctionSetAssignments[0]
	if fsa.Href != "/api/v2/edev/_EQLDEV3/fsa/2" ||
		fsa.Subscribable != 1 ||
		fsa.MRID != "DE045D141A8B335F96AFDE5AFECDBA09" ||
		fsa.Description != "FSA 2" ||
		fsa.Version != 1 {
		t.Fatalf("FSA = %#v", fsa)
	}
	if fsa.DERProgramListLink.Href != "/api/v2/edev/_EQLDEV3/fsa/2/derp" || fsa.DERProgramListLink.All != 1 {
		t.Fatalf("DERProgramListLink = %#v", fsa.DERProgramListLink)
	}
	if fsa.ResponseSetListLink.Href != "/api/v2/rsps" || fsa.ResponseSetListLink.All != 0 {
		t.Fatalf("ResponseSetListLink = %#v", fsa.ResponseSetListLink)
	}
	if fsa.TimeLink.Href != "/api/v2/tm" {
		t.Fatalf("TimeLink = %#v", fsa.TimeLink)
	}
}
