package models

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func TestParseResponseSetList(t *testing.T) {
	input := `<ResponseSetList xmlns="urn:ieee:std:2030.5:ns" href="/rsps" all="1" results="1" subscribable="1">
		<ResponseSet href="/rsps/1" subscribable="1">
			<mRID>response-set-1</mRID>
			<description>DER control responses</description>
			<version>7</version>
			<ResponseListLink href="/rsps/1/rsp" all="3" results="0"/>
		</ResponseSet>
	</ResponseSetList>`
	var list ResponseSetList
	if err := xml.Unmarshal([]byte(input), &list); err != nil {
		t.Fatal(err)
	}
	if list.Href != "/rsps" || list.All != 1 || list.Results != 1 || list.Subscribable != 1 {
		t.Fatalf("list = %#v", list)
	}
	if list.GetAll() != 1 || list.GetResults() != 1 {
		t.Fatalf("list counts = all:%d results:%d", list.GetAll(), list.GetResults())
	}
	if len(list.ResponseSets) != 1 {
		t.Fatalf("response sets = %#v", list.ResponseSets)
	}
	responseSet := list.ResponseSets[0]
	if responseSet.Href != "/rsps/1" ||
		responseSet.Subscribable != 1 ||
		responseSet.MRID != "response-set-1" ||
		responseSet.Description != "DER control responses" ||
		responseSet.Version != 7 {
		t.Fatalf("response set = %#v", responseSet)
	}
	if responseSet.ResponseListLink.Href != "/rsps/1/rsp" || responseSet.ResponseListLink.All != 3 {
		t.Fatalf("ResponseListLink = %#v", responseSet.ResponseListLink)
	}
}

func TestParseResponseList(t *testing.T) {
	input := `<ResponseList xmlns="urn:ieee:std:2030.5:ns" href="/rsps/1/rsp" all="2" results="2" subscribable="1">
		<Response href="/rsps/1/rsp/1">
			<createdDateTime>1682475000</createdDateTime>
			<endDeviceLFDI>4075DE6031E562ACF4D9EAA765A5B2ED00057269</endDeviceLFDI>
			<status>1</status>
			<subject>response-subject</subject>
		</Response>
		<DERControlResponse href="/rsps/1/rsp/2">
			<createdDateTime>1682475060</createdDateTime>
			<endDeviceLFDI>4075DE6031E562ACF4D9EAA765A5B2ED00057269</endDeviceLFDI>
			<status>7</status>
			<subject>control-mrid</subject>
		</DERControlResponse>
	</ResponseList>`
	var list ResponseList
	if err := xml.Unmarshal([]byte(input), &list); err != nil {
		t.Fatal(err)
	}
	if list.Href != "/rsps/1/rsp" || list.All != 2 || list.Results != 2 || list.Subscribable != 1 {
		t.Fatalf("list = %#v", list)
	}
	if list.GetAll() != 2 || list.GetResults() != 2 {
		t.Fatalf("list counts = all:%d results:%d", list.GetAll(), list.GetResults())
	}
	if len(list.Responses) != 1 {
		t.Fatalf("responses = %#v", list.Responses)
	}
	response := list.Responses[0]
	if response.Href != "/rsps/1/rsp/1" ||
		response.CreatedDateTime != time.Unix(1682475000, 0).UTC() ||
		response.EndDeviceLFDI != "4075DE6031E562ACF4D9EAA765A5B2ED00057269" ||
		response.Status != ResponseStatusEventReceived ||
		response.Subject != "response-subject" {
		t.Fatalf("response = %#v", response)
	}
	if len(list.DERControlResponses) != 1 {
		t.Fatalf("DERControlResponses = %#v", list.DERControlResponses)
	}
	derResponse := list.DERControlResponses[0]
	if derResponse.Href != "/rsps/1/rsp/2" ||
		derResponse.CreatedDateTime != time.Unix(1682475060, 0).UTC() ||
		derResponse.Status != ResponseStatusEventSuperseded ||
		derResponse.Subject != "control-mrid" {
		t.Fatalf("DERControlResponse = %#v", derResponse)
	}
}

func TestParseResponseRejectsNegativeStatus(t *testing.T) {
	input := `<Response xmlns="urn:ieee:std:2030.5:ns"><createdDateTime>1682475000</createdDateTime><endDeviceLFDI>lfdi</endDeviceLFDI><status>-1</status><subject>subject</subject></Response>`
	var response Response
	if err := xml.Unmarshal([]byte(input), &response); err == nil || !strings.Contains(err.Error(), "invalid Response status") {
		t.Fatalf("err = %v", err)
	}
}
