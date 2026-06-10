package csipaus

import (
	"encoding/json"
	"testing"
)

func TestActiveControlLimitSnapshotJSONMatchesPublishShape(t *testing.T) {
	export := &NumericLimit{Source: LimitSourceActive, Watts: 1234.5}
	importLimit := &NumericLimit{Source: LimitSourceFixedDefault, Watts: 900}
	connect := &BoolLimit{Source: LimitSourceDefault, Value: false}
	snapshot := NewActiveControlLimitSnapshot(ActiveLimits{
		OpModExpLimW: export,
		OpModImpLimW: importLimit,
		OpModConnect: connect,
	})
	body, err := snapshot.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["opModExpLimW"]["source"] != string(LimitSourceActive) || got["opModExpLimW"]["value"] != 1234.5 {
		t.Fatalf("opModExpLimW = %#v body=%s", got["opModExpLimW"], body)
	}
	if got["opModImpLimW"]["source"] != string(LimitSourceFixedDefault) || got["opModImpLimW"]["value"] != 900.0 {
		t.Fatalf("opModImpLimW = %#v body=%s", got["opModImpLimW"], body)
	}
	if got["opModConnect"]["source"] != string(LimitSourceDefault) || got["opModConnect"]["value"] != false {
		t.Fatalf("opModConnect = %#v body=%s", got["opModConnect"], body)
	}
	if _, ok := got["opModGenLimW"]; ok {
		t.Fatalf("undefined opModGenLimW should be omitted: %s", body)
	}
	if snapshot.Empty() {
		t.Fatal("snapshot should not be empty")
	}
	if !NewActiveControlLimitSnapshot(ActiveLimits{}).Empty() {
		t.Fatal("empty limits snapshot should be empty")
	}
}
