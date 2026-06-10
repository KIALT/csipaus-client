package models

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func TestMirrorUsagePointXML(t *testing.T) {
	mup := MirrorUsagePoint{
		MRID:                "mup-site",
		Description:         "Site Mirror Usage Point",
		RoleFlags:           RoleFlagsIsMirror | RoleFlagsIsPremisesAggregationPoint,
		ServiceCategoryKind: "0",
		Status:              "1",
		DeviceLFDI:          "lfdi",
		MirrorMeterReadings: []MirrorMeterReading{{
			MRID:        "real-power",
			Description: "Average Real Power",
			ReadingType: &ReadingType{
				Commodity:            "1",
				Kind:                 "37",
				DataQualifier:        "2",
				FlowDirection:        "1",
				Phase:                "0",
				PowerOfTenMultiplier: 0,
				UOM:                  "38",
			},
		}},
	}
	body := mustMarshalMirrorDocument(t, mup)
	want := derResourceXMLDeclaration + `<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns"><mRID>mup-site</mRID><description>Site Mirror Usage Point</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI><MirrorMeterReading><mRID>real-power</mRID><description>Average Real Power</description><ReadingType><commodity>1</commodity><dataQualifier>2</dataQualifier><flowDirection>1</flowDirection><kind>37</kind><powerOfTenMultiplier>0</powerOfTenMultiplier><uom>38</uom></ReadingType></MirrorMeterReading></MirrorUsagePoint>`
	if body != want {
		t.Fatalf("body = %s", body)
	}
}

func TestMirrorMeterReadingXML(t *testing.T) {
	start := time.Unix(1682475000, 0).UTC()
	end := start.Add(60 * time.Second)
	reading := MirrorMeterReadingDocument{MirrorMeterReading: MirrorMeterReading{
		MRID:           "real-power",
		Description:    "Average Real Power",
		LastUpdateTime: &start,
		NextUpdateTime: &end,
		Reading: &Reading{
			TimePeriod: &DateTimeInterval{Start: start, Duration: 60},
			Value:      1234,
		},
		ReadingType: &ReadingType{
			Commodity:            "1",
			Kind:                 "37",
			DataQualifier:        "2",
			FlowDirection:        "19",
			Phase:                "128",
			PowerOfTenMultiplier: 0,
			UOM:                  "38",
		},
	}}
	body := mustMarshalMirrorDocument(t, reading)
	if !strings.HasPrefix(body, derResourceXMLDeclaration+`<MirrorMeterReading xmlns="urn:ieee:std:2030.5:ns">`) ||
		!strings.Contains(body, `<lastUpdateTime>1682475000</lastUpdateTime>`) ||
		!strings.Contains(body, `<timePeriod><duration>60</duration><start>1682475000</start></timePeriod>`) ||
		!strings.Contains(body, `<phase>128</phase>`) {
		t.Fatalf("body = %s", body)
	}
}

func TestParseMirrorUsagePointPostRate(t *testing.T) {
	var mup MirrorUsagePoint
	if err := xml.Unmarshal([]byte(`<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="/mup/1"><mRID>mup</mRID><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI><postRate>300</postRate></MirrorUsagePoint>`), &mup); err != nil {
		t.Fatal(err)
	}
	if mup.Href != "/mup/1" || mup.PostRate != 300 || mup.RoleFlags != RoleFlagsIsMirror|RoleFlagsIsPremisesAggregationPoint {
		t.Fatalf("mup = %#v", mup)
	}
}

func mustMarshalMirrorDocument(t *testing.T, value any) string {
	t.Helper()
	body, err := xml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return derResourceXMLDeclaration + string(body)
}
