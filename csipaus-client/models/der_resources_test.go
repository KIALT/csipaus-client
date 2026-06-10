package models

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

const derResourceXMLDeclaration = `<?xml version="1.0"?>` + "\n"

func TestDERCapabilityXML(t *testing.T) {
	capability := DERCapability{
		ModesSupported:    DERControlTypeOpModConnect | DERControlTypeOpModEnergize | DERControlTypeOpModFixedW,
		DOEModesSupported: DOEControlTypeOpModExpLimW | DOEControlTypeOpModGenLimW,
		Type:              DERType(83),
		RtgMaxVA:          ActivePower{Multiplier: 0, Value: 5000},
		RtgMaxW:           ActivePower{Multiplier: 0, Value: 4900},
		RtgMaxVar:         ActivePower{Multiplier: 0, Value: 1200},
		RtgMaxVarNeg:      &ActivePower{Multiplier: 0, Value: -1200},
		RtgVNom:           &ActivePower{Multiplier: 0, Value: 230},
	}
	body := mustMarshalDocument(t, capability)
	want := derResourceXMLDeclaration + `<DERCapability xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns"><modesSupported>0000008C</modesSupported><rtgMaxVA><multiplier>0</multiplier><value>5000</value></rtgMaxVA><rtgMaxVar><multiplier>0</multiplier><value>1200</value></rtgMaxVar><rtgMaxVarNeg><multiplier>0</multiplier><value>-1200</value></rtgMaxVarNeg><rtgMaxW><multiplier>0</multiplier><value>4900</value></rtgMaxW><rtgVNom><multiplier>0</multiplier><value>230</value></rtgVNom><type>83</type><csipaus:doeModesSupported>05</csipaus:doeModesSupported></DERCapability>`
	if body != want {
		t.Fatalf("body = %s", body)
	}
}

func TestDERSettingsXML(t *testing.T) {
	settings := DERSettings{
		UpdatedTime:     time.Unix(1682475000, 0).UTC(),
		ModesEnabled:    DERControlTypeOpModConnect | DERControlTypeOpModEnergize | DERControlTypeOpModFixedW,
		DOEModesEnabled: DOEControlTypeOpModExpLimW | DOEControlTypeOpModGenLimW,
		SetGradW:        0,
		SetMaxVA:        &ActivePower{Multiplier: 0, Value: 5000},
		SetMaxW:         ActivePower{Multiplier: 0, Value: 4900},
		SetMaxVar:       &ActivePower{Multiplier: 0, Value: 1200},
	}
	body := mustMarshalDocument(t, settings)
	want := derResourceXMLDeclaration + `<DERSettings xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns"><modesEnabled>0000008C</modesEnabled><setGradW>0</setGradW><setMaxVA><multiplier>0</multiplier><value>5000</value></setMaxVA><setMaxVar><multiplier>0</multiplier><value>1200</value></setMaxVar><setMaxW><multiplier>0</multiplier><value>4900</value></setMaxW><updatedTime>1682475000</updatedTime><csipaus:doeModesEnabled>05</csipaus:doeModesEnabled></DERSettings>`
	if body != want {
		t.Fatalf("body = %s", body)
	}
}

func TestDERStatusXML(t *testing.T) {
	now := time.Unix(1682475000, 0).UTC()
	status := DERStatus{
		ReadingTime: now,
		OperationalModeStatus: OperationalModeStatus{
			DateTime: now,
			Value:    OperationalModeStatusOperationalMode,
		},
		GenConnectStatus: ConnectStatus{
			DateTime: now,
			Value:    ConnectStatusConnected | ConnectStatusAvailable | ConnectStatusOperating,
		},
		StorConnectStatus: &ConnectStatus{DateTime: now, Value: ConnectStatusAvailable},
	}
	body := mustMarshalDocument(t, status)
	want := derResourceXMLDeclaration + `<DERStatus xmlns="urn:ieee:std:2030.5:ns"><genConnectStatus><dateTime>1682475000</dateTime><value>07</value></genConnectStatus><operationalModeStatus><dateTime>1682475000</dateTime><value>2</value></operationalModeStatus><readingTime>1682475000</readingTime><storConnectStatus><dateTime>1682475000</dateTime><value>02</value></storConnectStatus></DERStatus>`
	if body != want {
		t.Fatalf("body = %s", body)
	}
}

func TestDERAvailabilityXML(t *testing.T) {
	body := mustMarshalDocument(t, DERAvailability{ReadingTime: time.Unix(1682475000, 0).UTC()})
	if body != derResourceXMLDeclaration+`<DERAvailability xmlns="urn:ieee:std:2030.5:ns"><readingTime>1682475000</readingTime></DERAvailability>` {
		t.Fatalf("body = %s", body)
	}
}

func TestDERCapabilityOptionalPowerFactorXML(t *testing.T) {
	body := mustMarshalDocument(t, DERCapability{
		ModesSupported:       DERControlTypeOpModConnect,
		DOEModesSupported:    DOEControlTypeOpModExpLimW,
		Type:                 DERType(4),
		RtgMaxVA:             ActivePower{Multiplier: 0, Value: 1},
		RtgMaxW:              ActivePower{Multiplier: 0, Value: 1},
		RtgMaxVar:            ActivePower{Multiplier: 0, Value: 1},
		RtgMinPFOverExcited:  &PowerFactor{Displacement: 95, Multiplier: -2},
		RtgMinPFUnderExcited: &PowerFactor{Displacement: 90, Multiplier: -2},
	})
	if !strings.Contains(body, `<rtgMinPFOverExcited><displacement>95</displacement><multiplier>-2</multiplier></rtgMinPFOverExcited>`) ||
		!strings.Contains(body, `<rtgMinPFUnderExcited><displacement>90</displacement><multiplier>-2</multiplier></rtgMinPFUnderExcited>`) {
		t.Fatalf("body = %s", body)
	}
}

func TestParseDERResourcesXML(t *testing.T) {
	var capability DERCapability
	if err := xml.Unmarshal([]byte(`<DERCapability xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/dercap" pollRate="30"><modesSupported>0000008C</modesSupported><rtgMaxVA><multiplier>0</multiplier><value>5000</value></rtgMaxVA><rtgMaxVar><multiplier>0</multiplier><value>1200</value></rtgMaxVar><rtgMaxVarNeg><multiplier>0</multiplier><value>-1200</value></rtgMaxVarNeg><rtgMaxW><multiplier>0</multiplier><value>4900</value></rtgMaxW><rtgMinPFOverExcited><displacement>95</displacement><multiplier>-2</multiplier></rtgMinPFOverExcited><rtgVNom><multiplier>0</multiplier><value>230</value></rtgVNom><type>83</type><csipaus:doeModesSupported>05</csipaus:doeModesSupported></DERCapability>`), &capability); err != nil {
		t.Fatal(err)
	}
	if capability.Href != "/der/1/dercap" ||
		capability.PollRate != 30 ||
		capability.ModesSupported != DERControlTypeOpModConnect|DERControlTypeOpModEnergize|DERControlTypeOpModFixedW ||
		capability.DOEModesSupported != DOEControlTypeOpModExpLimW|DOEControlTypeOpModGenLimW ||
		capability.RtgMaxW.Value != 4900 ||
		capability.RtgMaxVarNeg == nil ||
		capability.RtgMaxVarNeg.Value != -1200 ||
		capability.RtgMinPFOverExcited == nil ||
		capability.RtgMinPFOverExcited.Displacement != 95 ||
		capability.RtgVNom == nil ||
		capability.Type != DERType(83) {
		t.Fatalf("capability = %#v", capability)
	}

	var settings DERSettings
	if err := xml.Unmarshal([]byte(`<DERSettings xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/derg" pollRate="31"><modesEnabled>0000008C</modesEnabled><setGradW>1200</setGradW><setMaxVA><multiplier>0</multiplier><value>5000</value></setMaxVA><setMaxW><multiplier>0</multiplier><value>4900</value></setMaxW><updatedTime>1682475000</updatedTime><csipaus:doeModesEnabled>05</csipaus:doeModesEnabled></DERSettings>`), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Href != "/der/1/derg" ||
		settings.PollRate != 31 ||
		settings.ModesEnabled != DERControlTypeOpModConnect|DERControlTypeOpModEnergize|DERControlTypeOpModFixedW ||
		settings.DOEModesEnabled != DOEControlTypeOpModExpLimW|DOEControlTypeOpModGenLimW ||
		settings.SetGradW != 1200 ||
		settings.SetMaxVA == nil ||
		settings.SetMaxVA.Value != 5000 ||
		settings.SetMaxW.Value != 4900 ||
		settings.UpdatedTime != time.Unix(1682475000, 0).UTC() {
		t.Fatalf("settings = %#v", settings)
	}

	var status DERStatus
	if err := xml.Unmarshal([]byte(`<DERStatus xmlns="urn:ieee:std:2030.5:ns" href="/der/1/ders" pollRate="32"><genConnectStatus><dateTime>1682475000</dateTime><value>07</value></genConnectStatus><operationalModeStatus><dateTime>1682475000</dateTime><value>2</value></operationalModeStatus><readingTime>1682475000</readingTime><stateOfChargeStatus><dateTime>1682475001</dateTime><value>72</value></stateOfChargeStatus><storConnectStatus><dateTime>1682475002</dateTime><value>02</value></storConnectStatus></DERStatus>`), &status); err != nil {
		t.Fatal(err)
	}
	if status.Href != "/der/1/ders" ||
		status.PollRate != 32 ||
		status.GenConnectStatus.Value != ConnectStatusConnected|ConnectStatusAvailable|ConnectStatusOperating ||
		status.OperationalModeStatus.Value != OperationalModeStatusOperationalMode ||
		status.ReadingTime != time.Unix(1682475000, 0).UTC() ||
		status.StateOfChargeStatus == nil ||
		status.StateOfChargeStatus.Value != 72 ||
		status.StorConnectStatus == nil ||
		status.StorConnectStatus.Value != ConnectStatusAvailable {
		t.Fatalf("status = %#v", status)
	}

	var availability DERAvailability
	if err := xml.Unmarshal([]byte(`<DERAvailability xmlns="urn:ieee:std:2030.5:ns" href="/der/1/dera" pollRate="33"><readingTime>1682475000</readingTime></DERAvailability>`), &availability); err != nil {
		t.Fatal(err)
	}
	if availability.Href != "/der/1/dera" || availability.PollRate != 33 || availability.ReadingTime != time.Unix(1682475000, 0).UTC() {
		t.Fatalf("availability = %#v", availability)
	}
}

func mustMarshalDocument(t *testing.T, value any) string {
	t.Helper()
	body, err := xml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return derResourceXMLDeclaration + string(body)
}
