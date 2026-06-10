package models

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestUsagePointBaseXML(t *testing.T) {
	var base UsagePointBase
	input := `<UsagePointBase xmlns="urn:ieee:std:2030.5:ns" href="/upt/1"><mRID>up-1</mRID><description>Site</description><version>7</version><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status></UsagePointBase>`
	if err := xml.Unmarshal([]byte(input), &base); err != nil {
		t.Fatal(err)
	}
	if base.Href != "/upt/1" ||
		base.MRID != "up-1" ||
		base.Description != "Site" ||
		base.Version == nil ||
		*base.Version != 7 ||
		base.RoleFlags != RoleFlagsIsMirror|RoleFlagsIsPremisesAggregationPoint ||
		base.ServiceCategoryKind != ServiceKindElectricity ||
		base.Status != UsagePointBaseStatusOn {
		t.Fatalf("base = %#v", base)
	}
	body, err := xml.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	out := string(body)
	for _, want := range []string{
		`<UsagePointBase xmlns="urn:ieee:std:2030.5:ns" href="/upt/1">`,
		`<mRID>up-1</mRID>`,
		`<version>7</version>`,
		`<roleFlags>03</roleFlags>`,
		`<serviceCategoryKind>0</serviceCategoryKind>`,
		`<status>1</status>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("body missing %q: %s", want, out)
		}
	}
}

func TestMirrorUsagePointExportsUsagePointBase(t *testing.T) {
	version := 3
	mup := MirrorUsagePoint{
		Href:                "/mup/1",
		MRID:                "mup-site",
		Description:         "Site Mirror Usage Point",
		Version:             &version,
		RoleFlags:           RoleFlagsIsMirror | RoleFlagsIsPremisesAggregationPoint,
		ServiceCategoryKind: ServiceKindElectricity,
		Status:              UsagePointBaseStatusOn,
	}
	base := mup.UsagePointBase()
	if base.Href != mup.Href ||
		base.MRID != mup.MRID ||
		base.Description != mup.Description ||
		base.Version == nil ||
		*base.Version != version ||
		base.RoleFlags != mup.RoleFlags ||
		base.ServiceCategoryKind != mup.ServiceCategoryKind ||
		base.Status != mup.Status {
		t.Fatalf("base = %#v, mup = %#v", base, mup)
	}
	mup.SetUsagePointBase(UsagePointBase{
		Href:                "/mup/2",
		MRID:                "mup-der",
		Description:         "DER Mirror Usage Point",
		Version:             intPtr(4),
		RoleFlags:           RoleFlagsIsMirror | RoleFlagsIsDER | RoleFlagsIsSubmeter,
		ServiceCategoryKind: ServiceKindElectricity,
		Status:              UsagePointBaseStatusOff,
	})
	if mup.Href != "/mup/2" || mup.MRID != "mup-der" || mup.Version == nil || *mup.Version != 4 || mup.Status != UsagePointBaseStatusOff || mup.RoleFlags&RoleFlagsIsDER == 0 {
		t.Fatalf("mup = %#v", mup)
	}
}

func TestMirrorUsagePointParsesUsagePointBaseVersion(t *testing.T) {
	var mup MirrorUsagePoint
	input := `<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="/mup/1"><mRID>mup</mRID><description>Site</description><version>7</version><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI></MirrorUsagePoint>`
	if err := xml.Unmarshal([]byte(input), &mup); err != nil {
		t.Fatal(err)
	}
	if mup.Href != "/mup/1" || mup.Version == nil || *mup.Version != 7 {
		t.Fatalf("mup = %#v", mup)
	}
	body, err := xml.Marshal(mup)
	if err != nil {
		t.Fatal(err)
	}
	out := string(body)
	if !strings.Contains(out, `href="/mup/1"`) || !strings.Contains(out, `<version>7</version>`) {
		t.Fatalf("body = %s", out)
	}
}

func intPtr(value int) *int {
	return &value
}
