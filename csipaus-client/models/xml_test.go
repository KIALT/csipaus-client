package models

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

const testXMLDeclaration = `<?xml version="1.0"?>` + "\n"

func TestParseDERControlListWithCSIPAUSNamespaces(t *testing.T) {
	input := `<DERControlList href="/derc" xmlns="urn:ieee:std:2030.5:ns" xmlns:ns2="https://csipaus.org/ns" all="1" results="1">
		<DERControl replyTo="/rsp" responseRequired="03" href="/derc/1">
			<mRID>control1</mRID>
			<creationTime>100</creationTime>
			<EventStatus>
				<currentStatus>0</currentStatus>
				<dateTime>100</dateTime>
				<potentiallySuperseded>false</potentiallySuperseded>
			</EventStatus>
			<interval><duration>300</duration><start>900</start></interval>
			<DERControlBase>
				<ns2:opModExpLimW><multiplier>0</multiplier><value>2512</value></ns2:opModExpLimW>
				<ns2:opModImpLimW><multiplier>1</multiplier><value>25</value></ns2:opModImpLimW>
				<opModConnect>true</opModConnect>
			</DERControlBase>
		</DERControl>
	</DERControlList>`
	var list DERControlList
	if err := xml.Unmarshal([]byte(input), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.DERControls) != 1 {
		t.Fatalf("DERControls length = %d", len(list.DERControls))
	}
	control := list.DERControls[0]
	if control.CreationTime != time.Unix(100, 0).UTC() {
		t.Fatalf("creation time = %s", control.CreationTime)
	}
	if control.DERControlBase.OpModExpLimW == nil || control.DERControlBase.OpModExpLimW.Value != 2512 {
		t.Fatalf("opModExpLimW = %#v", control.DERControlBase.OpModExpLimW)
	}
	if control.DERControlBase.OpModImpLimW == nil || control.DERControlBase.OpModImpLimW.Watts() != 250 {
		t.Fatalf("opModImpLimW = %#v", control.DERControlBase.OpModImpLimW)
	}
	if control.DERControlBase.OpModConnect == nil || !*control.DERControlBase.OpModConnect {
		t.Fatalf("opModConnect = %#v", control.DERControlBase.OpModConnect)
	}
	if control.ResponseRequired != ResponseRequiredMessageReceived|ResponseRequiredSpecific {
		t.Fatalf("responseRequired = %#v", control.ResponseRequired)
	}
}

func TestParseDiscoveryModels(t *testing.T) {
	var dcap DeviceCapability
	if err := xml.Unmarshal([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1" results="1"/></DeviceCapability>`), &dcap); err != nil {
		t.Fatal(err)
	}
	if dcap.EndDeviceListLink.Href != "/edev" {
		t.Fatalf("EndDeviceListLink = %#v", dcap.EndDeviceListLink)
	}
	var programs DERProgramList
	if err := xml.Unmarshal([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns"><DERProgram><mRID>p1</mRID><primacy>102</primacy><DefaultDERControlLink href="/dderc"/><DERControlListLink href="/derc"/></DERProgram></DERProgramList>`), &programs); err != nil {
		t.Fatal(err)
	}
	if programs.DERPrograms[0].Primacy != 102 || programs.DERPrograms[0].DERControlListLink.Href != "/derc" {
		t.Fatalf("program = %#v", programs.DERPrograms[0])
	}
}

func TestParseDefaultDERControlRampRates(t *testing.T) {
	var control DefaultDERControl
	input := `<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns" href="/dderc" subscribable="0"><mRID>dderc</mRID><description>Default</description><version>7</version><setGradW>27</setGradW><setSoftGradW>1</setSoftGradW><DERControlBase><rampTms>125</rampTms></DERControlBase></DefaultDERControl>`
	if err := xml.Unmarshal([]byte(input), &control); err != nil {
		t.Fatal(err)
	}
	if control.Href != "/dderc" ||
		control.MRID != "dderc" ||
		control.Version == nil ||
		*control.Version != 7 ||
		control.SetGradW == nil ||
		*control.SetGradW != 27 ||
		control.SetSoftGradW == nil ||
		*control.SetSoftGradW != 1 ||
		control.DERControlBase.RampTms == nil ||
		*control.DERControlBase.RampTms != 125 {
		t.Fatalf("control = %#v", control)
	}
}

func TestGenerateDERControlResponseXML(t *testing.T) {
	response := NewDERControlResponse(
		time.Unix(1682475000, 0),
		"4075DE6031E562ACF4D9EAA765A5B2ED00057269",
		ResponseStatusEventReceived,
		"DC1B27AC943B44AC87DAF7E162B6F6D4",
	)
	body, err := marshalXMLDocument(response)
	if err != nil {
		t.Fatal(err)
	}
	want := testXMLDeclaration + `<DERControlResponse xmlns="urn:ieee:std:2030.5:ns"><createdDateTime>1682475000</createdDateTime><endDeviceLFDI>4075DE6031E562ACF4D9EAA765A5B2ED00057269</endDeviceLFDI><status>1</status><subject>DC1B27AC943B44AC87DAF7E162B6F6D4</subject></DERControlResponse>`
	if string(body) != want {
		t.Fatalf("body = %s", body)
	}
}

func TestParseDERControlResponseXML(t *testing.T) {
	input := `<DERControlResponse xmlns="urn:ieee:std:2030.5:ns">
		<createdDateTime>1682475000</createdDateTime>
		<endDeviceLFDI>4075DE6031E562ACF4D9EAA765A5B2ED00057269</endDeviceLFDI>
		<status>7</status>
		<subject>DC1B27AC943B44AC87DAF7E162B6F6D4</subject>
	</DERControlResponse>`
	var response DERControlResponse
	if err := xml.Unmarshal([]byte(input), &response); err != nil {
		t.Fatal(err)
	}
	if response.CreatedDateTime != time.Unix(1682475000, 0).UTC() ||
		response.EndDeviceLFDI != "4075DE6031E562ACF4D9EAA765A5B2ED00057269" ||
		response.Status != ResponseStatusEventSuperseded ||
		response.Subject != "DC1B27AC943B44AC87DAF7E162B6F6D4" {
		t.Fatalf("response = %#v", response)
	}
	body, err := marshalXMLDocument(response)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `<status>7</status>`) || !strings.Contains(string(body), `<subject>DC1B27AC943B44AC87DAF7E162B6F6D4</subject>`) {
		t.Fatalf("roundtrip body = %s", body)
	}
}

func TestParseDERControlResponseRejectsNegativeStatus(t *testing.T) {
	input := `<DERControlResponse xmlns="urn:ieee:std:2030.5:ns"><createdDateTime>1682475000</createdDateTime><endDeviceLFDI>lfdi</endDeviceLFDI><status>-1</status><subject>subject</subject></DERControlResponse>`
	var response DERControlResponse
	if err := xml.Unmarshal([]byte(input), &response); err == nil || !strings.Contains(err.Error(), "invalid DERControlResponse status") {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateEndDeviceXML(t *testing.T) {
	endDevice := NewEndDevice("B1857F74B5DA25E82E78BE34877221CB89D55F45", "476530583793", time.Unix(1682464920, 0), true)
	body, err := marshalXMLDocument(endDevice)
	if err != nil {
		t.Fatal(err)
	}
	want := testXMLDeclaration + `<EndDevice xmlns="urn:ieee:std:2030.5:ns"><lFDI>B1857F74B5DA25E82E78BE34877221CB89D55F45</lFDI><sFDI>476530583793</sFDI><changedTime>1682464920</changedTime><enabled>1</enabled></EndDevice>`
	if string(body) != want {
		t.Fatalf("body = %s", body)
	}
}

func TestGenerateConnectionPointXML(t *testing.T) {
	body, err := marshalXMLDocument(NewConnectionPoint("1234567890"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(body), testXMLDeclaration) ||
		!strings.Contains(string(body), `<csipaus:ConnectionPoint xmlns:csipaus="https://csipaus.org/ns">`) ||
		!strings.Contains(string(body), `<csipaus:connectionPointId>1234567890</csipaus:connectionPointId>`) {
		t.Fatalf("body = %s", body)
	}
}

func TestParseTimeRegistrationAndDERListModels(t *testing.T) {
	var sepTime Time
	if err := xml.Unmarshal([]byte(`<Time xmlns="urn:ieee:std:2030.5:ns" href="/tm" pollRate="30"><currentTime>1682475000</currentTime><dstEndTime>1682476000</dstEndTime><dstOffset>3600</dstOffset><dstStartTime>1682474000</dstStartTime><localTime>1682478600</localTime><quality>7</quality><tzOffset>36000</tzOffset></Time>`), &sepTime); err != nil {
		t.Fatal(err)
	}
	if sepTime.Href != "/tm" || sepTime.PollRate != 30 || sepTime.CurrentTime != time.Unix(1682475000, 0).UTC() || sepTime.LocalTime == nil || sepTime.Quality != "7" {
		t.Fatalf("time = %#v", sepTime)
	}

	var registration Registration
	if err := xml.Unmarshal([]byte(`<Registration xmlns="urn:ieee:std:2030.5:ns" href="/reg" pollRate="60"><dateTimeRegistered>1682470000</dateTimeRegistered><pIN>12345</pIN></Registration>`), &registration); err != nil {
		t.Fatal(err)
	}
	if registration.Href != "/reg" || registration.PollRate != 60 || registration.DateTimeRegistered != time.Unix(1682470000, 0).UTC() || registration.PIN != 12345 {
		t.Fatalf("registration = %#v", registration)
	}

	var derList DERList
	if err := xml.Unmarshal([]byte(`<DERList xmlns="urn:ieee:std:2030.5:ns" href="/der" pollRate="45" all="1" results="1"><DER href="/der/1"><DERAvailabilityLink href="/der/1/dera"/><DERCapabilityLink href="/der/1/dercap"/><DERSettingsLink href="/der/1/derg"/><DERStatusLink href="/der/1/ders"/></DER></DERList>`), &derList); err != nil {
		t.Fatal(err)
	}
	if derList.PollRate != 45 || len(derList.DERs) != 1 || derList.DERs[0].DERStatusLink.Href != "/der/1/ders" {
		t.Fatalf("derList = %#v", derList)
	}
}

func marshalXMLDocument(value any) ([]byte, error) {
	body, err := xml.Marshal(value)
	if err != nil {
		return nil, err
	}
	return append([]byte(testXMLDeclaration), body...), nil
}
