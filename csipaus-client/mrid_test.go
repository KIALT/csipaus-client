package csipaus

import (
	"errors"
	"testing"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestGenerateUsagePointMRIDMatchesOpenDynamicPattern(t *testing.T) {
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	site, err := GenerateUsagePointMRID(lfdi, models.RoleFlagsIsMirror|models.RoleFlagsIsPremisesAggregationPoint, "12345")
	if err != nil {
		t.Fatal(err)
	}
	if site != "B9A8A75E324D2312AD09F80300012345" {
		t.Fatalf("site mRID = %s", site)
	}
	der, err := GenerateUsagePointMRID(lfdi, models.RoleFlagsIsMirror|models.RoleFlagsIsDER|models.RoleFlagsIsSubmeter, "12345")
	if err != nil {
		t.Fatal(err)
	}
	if der != "B9A8A75E324D2312AD09F84900012345" {
		t.Fatalf("DER mRID = %s", der)
	}
}

func TestGenerateMeterReadingMRIDMatchesOpenDynamicPattern(t *testing.T) {
	mrid, err := GenerateMeterReadingMRID("Average Real Power (W)", models.RoleFlagsIsMirror|models.RoleFlagsIsDER|models.RoleFlagsIsSubmeter, "12345")
	if err != nil {
		t.Fatal(err)
	}
	if mrid != "FC5ACDBAD6E6F0362CC0C14900012345" {
		t.Fatalf("meter reading mRID = %s", mrid)
	}
}

func TestGenerateMRIDValidatesInputs(t *testing.T) {
	if _, err := GenerateUsagePointMRID("", models.RoleFlagsIsMirror, "12345"); !errors.Is(err, ErrLFDIMissing) {
		t.Fatalf("missing LFDI err = %v", err)
	}
	if _, err := GenerateUsagePointMRID("B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E", models.RoleFlagsIsMirror, ""); !errors.Is(err, ErrPENMissing) {
		t.Fatalf("missing PEN err = %v", err)
	}
	if _, err := GenerateMeterReadingMRID("Average Real Power (W)", models.RoleFlagsIsMirror, ""); !errors.Is(err, ErrPENMissing) {
		t.Fatalf("missing meter reading PEN err = %v", err)
	}
}

func TestClientCarriesNormalizedPENForMRIDGeneration(t *testing.T) {
	client, err := NewClient(ClientOptions{
		BaseURL: "https://example.invalid/dcap",
		PEN:     "12345",
		Identifiers: CertificateIdentifiers{
			LFDI: "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.PEN != "00012345" {
		t.Fatalf("PEN = %q", client.PEN)
	}
	mrid, err := client.GenerateUsagePointMRID(client.LFDI, models.RoleFlagsIsMirror|models.RoleFlagsIsPremisesAggregationPoint)
	if err != nil {
		t.Fatal(err)
	}
	if mrid != "B9A8A75E324D2312AD09F80300012345" {
		t.Fatalf("mRID = %s", mrid)
	}
}
