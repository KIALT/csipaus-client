package csipaus

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestCreateMirrorUsagePoint(t *testing.T) {
	var postBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/mup":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			postBody = string(body)
			w.Header().Set("Location", "/mup/1")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && r.URL.Path == "/mup/1":
			_, _ = w.Write([]byte(`<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="/mup/1"><mRID>mup-site</mRID><description>Site</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI><postRate>120</postRate></MirrorUsagePoint>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	created, err := CreateMirrorUsagePoint(context.Background(), client, "/mup", models.MirrorUsagePoint{
		MRID:                "mup-site",
		Description:         "Site",
		RoleFlags:           models.RoleFlagsIsMirror | models.RoleFlagsIsPremisesAggregationPoint,
		ServiceCategoryKind: "0",
		Status:              "1",
		DeviceLFDI:          "lfdi",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Href != "/mup/1" || created.PostRate != 120 {
		t.Fatalf("created = %#v", created)
	}
	if !strings.HasPrefix(postBody, xmlDeclaration) || !strings.Contains(postBody, `<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns">`) {
		t.Fatalf("post body = %s", postBody)
	}
}

func TestCreateMirrorUsagePointMissingLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = CreateMirrorUsagePoint(context.Background(), client, "/mup", models.MirrorUsagePoint{})
	if !errors.Is(err, ErrMirrorUsagePointLocationMissing) {
		t.Fatalf("err = %v", err)
	}
}

func TestPostMirrorMeterReading(t *testing.T) {
	var path string
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		body = string(raw)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(1682475000, 0).UTC()
	if err := PostMirrorMeterReading(context.Background(), client, "/mup/1", models.MirrorMeterReading{
		MRID:        "real-power",
		Description: "Average Real Power",
		Reading:     &models.Reading{TimePeriod: &models.DateTimeInterval{Start: start, Duration: 60}, Value: 100},
	}); err != nil {
		t.Fatal(err)
	}
	if path != "/mup/1" || !strings.HasPrefix(body, xmlDeclaration) || !strings.Contains(body, `<MirrorMeterReading xmlns="urn:ieee:std:2030.5:ns">`) {
		t.Fatalf("path=%s body=%s", path, body)
	}
}

func TestMirrorUsagePointReporterPostRateAggregation(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/1", PostRate: 60})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	reporter.AddSample(TelemetrySample{Time: time.Unix(20, 0).UTC(), Values: map[string]float64{"realPower": 200}})
	reporter.AddSample(TelemetrySample{Time: time.Unix(65, 0).UTC(), Values: map[string]float64{"realPower": 999}})
	count, err := reporter.FlushCompleted(context.Background(), client, time.Unix(60, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(bodies) != 1 {
		t.Fatalf("count=%d bodies=%d", count, len(bodies))
	}
	if !strings.Contains(bodies[0], `<timePeriod><duration>60</duration><start>0</start></timePeriod>`) ||
		!strings.Contains(bodies[0], `<value>150</value>`) {
		t.Fatalf("body = %s", bodies[0])
	}
	count, err = reporter.FlushCompleted(context.Background(), client, time.Unix(120, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(bodies) != 2 || !strings.Contains(bodies[1], `<start>60</start>`) || !strings.Contains(bodies[1], `<value>999</value>`) {
		t.Fatalf("count=%d bodies=%#v", count, bodies)
	}
}

func TestMirrorUsagePointReporterDefaultPostRateIs300Seconds(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/1"})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	count, err := reporter.FlushCompleted(context.Background(), client, time.Unix(60, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || len(bodies) != 0 {
		t.Fatalf("count=%d bodies=%d", count, len(bodies))
	}
	count, err = reporter.FlushCompleted(context.Background(), client, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(bodies) != 1 ||
		!strings.Contains(bodies[0], `<timePeriod><duration>300</duration><start>0</start></timePeriod>`) {
		t.Fatalf("count=%d bodies=%#v", count, bodies)
	}
}

func TestMirrorUsagePointReporterFailedPostRequiresRebuild(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("missing mup"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	reporter := NewMirrorUsagePointReporter(NewDERMirrorUsagePointConfig("mup-der", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/der", PostRate: 60})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	count, err := reporter.FlushCompleted(context.Background(), client, time.Unix(60, 0).UTC())
	if err == nil || !strings.Contains(err.Error(), "missing mup") {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if !reporter.NeedsRebuild() {
		t.Fatal("reporter did not mark itself for rebuild")
	}
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/der2", PostRate: 60})
	count, err = reporter.FlushCompleted(context.Background(), client, time.Unix(120, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || requests != 2 {
		t.Fatalf("count=%d requests=%d", count, requests)
	}
}

func TestStateSyncMirrorUsagePointListReusesAndRebuildsReporters(t *testing.T) {
	state := NewState()
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	state.MirrorUsagePointReporters["site"] = reporter

	state.SyncMirrorUsagePointList(models.MirrorUsagePointList{
		Href:     "/mup",
		All:      1,
		Results:  1,
		PollRate: 45,
		MirrorUsagePoints: []models.MirrorUsagePoint{{
			Href:                "/mup/site",
			MRID:                "mup-site",
			Description:         "Site Measurement",
			RoleFlags:           models.RoleFlagsIsMirror | models.RoleFlagsIsPremisesAggregationPoint,
			ServiceCategoryKind: models.ServiceKindElectricity,
			Status:              models.UsagePointBaseStatusOn,
			DeviceLFDI:          "lfdi",
			PostRate:            60,
		}},
	})
	if state.MirrorUsagePointList == nil || state.MirrorUsagePointList.PollRate != 45 {
		t.Fatalf("MirrorUsagePointList = %#v", state.MirrorUsagePointList)
	}
	if reporter.NeedsRebuild() || reporter.mup == nil || reporter.mup.Href != "/mup/site" || reporter.mup.PostRate != 60 {
		t.Fatalf("reporter after reuse = %#v needsRebuild=%v", reporter.mup, reporter.NeedsRebuild())
	}

	state.SyncMirrorUsagePointList(models.MirrorUsagePointList{Href: "/mup", All: 0, Results: 0})
	if state.MirrorUsagePointList == nil || len(state.MirrorUsagePointList.MirrorUsagePoints) != 0 {
		t.Fatalf("MirrorUsagePointList after delete = %#v", state.MirrorUsagePointList)
	}
	if !reporter.NeedsRebuild() {
		t.Fatal("reporter was not marked for rebuild after its MirrorUsagePoint disappeared")
	}
}

func TestConfigureDefaultMirrorUsagePointReporters(t *testing.T) {
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	state := NewState()
	if err := ConfigureDefaultMirrorUsagePointReporters(state, lfdi, "12345"); err != nil {
		t.Fatal(err)
	}
	site := state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName]
	der := state.MirrorUsagePointReporters[DefaultDERMirrorUsagePointReporterName]
	if site == nil || der == nil {
		t.Fatalf("reporters = %#v", state.MirrorUsagePointReporters)
	}
	siteDefinition := site.MirrorUsagePointDefinition()
	if siteDefinition.MRID != "B9A8A75E324D2312AD09F80300012345" ||
		siteDefinition.DeviceLFDI != lfdi ||
		siteDefinition.RoleFlags != models.RoleFlagsIsMirror|models.RoleFlagsIsPremisesAggregationPoint {
		t.Fatalf("site definition = %#v", siteDefinition)
	}
	assertDefaultReadingDefinitions(t, site.config.Readings, map[string]models.ReadingType{
		"realPower":     {FlowDirection: "1", UOM: "38"},
		"reactivePower": {FlowDirection: "1", UOM: "63"},
		"voltage":       {FlowDirection: "1", UOM: "29"},
		"frequency":     {FlowDirection: "1", UOM: "33"},
	})
	if len(siteDefinition.MirrorMeterReadings) != 4 {
		t.Fatalf("site readings = %#v", siteDefinition.MirrorMeterReadings)
	}
	derDefinition := der.MirrorUsagePointDefinition()
	if derDefinition.MRID != "B9A8A75E324D2312AD09F84900012345" ||
		derDefinition.DeviceLFDI != lfdi ||
		derDefinition.RoleFlags != models.RoleFlagsIsMirror|models.RoleFlagsIsDER|models.RoleFlagsIsSubmeter {
		t.Fatalf("DER definition = %#v", derDefinition)
	}
	assertDefaultReadingDefinitions(t, der.config.Readings, map[string]models.ReadingType{
		"realPower":     {FlowDirection: "19", UOM: "38"},
		"reactivePower": {FlowDirection: "19", UOM: "63"},
		"apparentPower": {FlowDirection: "19", UOM: "61"},
		"voltage":       {FlowDirection: "19", UOM: "29"},
		"frequency":     {FlowDirection: "19", UOM: "33"},
	})
	if len(derDefinition.MirrorMeterReadings) != 5 {
		t.Fatalf("DER readings = %#v", derDefinition.MirrorMeterReadings)
	}
}

func TestDefaultSiteMirrorUsagePointReporterFlushesAllSampleReadings(t *testing.T) {
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	if err := ConfigureDefaultMirrorUsagePointReporters(state, lfdi, "12345"); err != nil {
		t.Fatal(err)
	}
	reporter := state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName]
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/site", PostRate: 60})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{
		"realPower":     100,
		"reactivePower": 25,
		"voltage":       230,
		"frequency":     50,
	}})
	count, err := reporter.FlushCompleted(context.Background(), client, time.Unix(60, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 4 || len(bodies) != 4 {
		t.Fatalf("count=%d bodies=%d", count, len(bodies))
	}
	for _, want := range []string{
		`<description>Site Avg Real Power (W) - Net</description>`,
		`<description>Site Avg Reactive Power (VAR)</description>`,
		`<description>Site Average Voltage (V)</description>`,
		`<description>Site Average Frequency (Hz)</description>`,
	} {
		if !strings.Contains(strings.Join(bodies, "\n"), want) {
			t.Fatalf("missing %s in bodies=%#v", want, bodies)
		}
	}
}

func TestDefaultDERMirrorUsagePointReporterFlushesAllSampleReadings(t *testing.T) {
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(raw))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	if err := ConfigureDefaultMirrorUsagePointReporters(state, lfdi, "12345"); err != nil {
		t.Fatal(err)
	}
	reporter := state.MirrorUsagePointReporters[DefaultDERMirrorUsagePointReporterName]
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/der", PostRate: 60})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{
		"realPower":     100,
		"reactivePower": 25,
		"apparentPower": 110,
		"voltage":       230,
		"frequency":     50,
	}})
	count, err := reporter.FlushCompleted(context.Background(), client, time.Unix(60, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if count != 5 || len(bodies) != 5 {
		t.Fatalf("count=%d bodies=%d", count, len(bodies))
	}
	joined := strings.Join(bodies, "\n")
	for _, want := range []string{
		`<description>DER Average Real Power (W) - Net</description>`,
		`<description>DER Avg Reactive Power (VAR)</description>`,
		`<description>DER Average Apparent Power (VA)</description>`,
		`<description>DER Average Voltage (V)</description>`,
		`<description>DER Average Frequency (Hz)</description>`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in bodies=%#v", want, bodies)
		}
	}
}

func TestMirrorUsagePointReporterDefinitionsMatchOpenDynamicDescriptions(t *testing.T) {
	site := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", nil)).MirrorUsagePointDefinition()
	if site.Description != "Site Measurement" {
		t.Fatalf("site description = %q", site.Description)
	}
	der := NewMirrorUsagePointReporter(NewDERMirrorUsagePointConfig("mup-der", "lfdi", nil)).MirrorUsagePointDefinition()
	if der.Description != "DER Measurement" {
		t.Fatalf("DER description = %q", der.Description)
	}
}

func TestMirrorUsagePointReporterBufferIsCapped(t *testing.T) {
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", nil))
	readings := make([]models.MirrorMeterReading, mirrorMeterReadingBufferLimit+1)
	for i := range readings {
		readings[i] = models.MirrorMeterReading{MRID: "reading"}
	}
	readings[0].MRID = "oldest"
	readings[len(readings)-1].MRID = "newest"
	reporter.bufferReadings(readings...)
	if len(reporter.buffer) != mirrorMeterReadingBufferLimit {
		t.Fatalf("buffer length = %d", len(reporter.buffer))
	}
	if reporter.buffer[0].MRID == "oldest" || reporter.buffer[len(reporter.buffer)-1].MRID != "newest" {
		t.Fatalf("buffer bounds = first:%s last:%s", reporter.buffer[0].MRID, reporter.buffer[len(reporter.buffer)-1].MRID)
	}
}

func TestMirrorUsagePointReporterSnapshotRestoreUsesValueSemantics(t *testing.T) {
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/1", MRID: "mup-site", MirrorMeterReadings: []models.MirrorMeterReading{{MRID: "reading"}}})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	reporter.bufferReadings(models.MirrorMeterReading{MRID: "buffered"})
	snapshot := reporter.Snapshot()
	snapshot.MirrorUsagePoint.Href = "/changed"
	snapshot.Samples[0].Values["realPower"] = 999
	snapshot.Buffer[0].MRID = "changed"
	if reporter.mup.Href != "/mup/1" || reporter.samples[0].Values["realPower"] != 100 || reporter.buffer[0].MRID != "buffered" {
		t.Fatalf("snapshot mutated reporter: %#v %#v %#v", reporter.mup, reporter.samples, reporter.buffer)
	}

	restored := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	restored.Restore(reporter.Snapshot())
	if restored.mup == nil || restored.mup.Href != "/mup/1" {
		t.Fatalf("restored mup = %#v", restored.mup)
	}
	if len(restored.samples) != 1 || restored.samples[0].Values["realPower"] != 100 {
		t.Fatalf("restored samples = %#v", restored.samples)
	}
	if len(restored.buffer) != 1 || restored.buffer[0].MRID != "buffered" {
		t.Fatalf("restored buffer = %#v", restored.buffer)
	}
}

func TestStateMirrorTelemetryCache(t *testing.T) {
	cacheDir := t.TempDir()
	state := NewState()
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/1", MRID: "mup-site"})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	reporter.bufferReadings(models.MirrorMeterReading{MRID: "buffered"})
	state.MirrorUsagePointReporters["site"] = reporter
	if err := state.SaveMirrorTelemetryCache(cacheDir); err != nil {
		t.Fatal(err)
	}

	restored := NewState()
	restored.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	restored.MirrorUsagePointReporters["unused"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("unused", "lfdi", nil))
	ok, err := restored.LoadMirrorTelemetryCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cache was not loaded")
	}
	site := restored.MirrorUsagePointReporters["site"]
	if site.mup == nil || site.mup.Href != "/mup/1" {
		t.Fatalf("site mup = %#v", site.mup)
	}
	if len(site.samples) != 1 || site.samples[0].Values["realPower"] != 100 {
		t.Fatalf("site samples = %#v", site.samples)
	}
	if len(site.buffer) != 1 || site.buffer[0].MRID != "buffered" {
		t.Fatalf("site buffer = %#v", site.buffer)
	}
	if restored.MirrorUsagePointReporters["unused"].mup != nil {
		t.Fatal("unused reporter was unexpectedly restored")
	}
}

func TestStateMirrorTelemetryCacheMigratesDefaultReporterAddedReadings(t *testing.T) {
	cacheDir := t.TempDir()
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	oldReading, err := DefaultRealPowerMirrorReadingDefinition(models.RoleFlagsIsMirror|models.RoleFlagsIsPremisesAggregationPoint, "12345", "1")
	if err != nil {
		t.Fatal(err)
	}
	cached := NewState()
	oldReporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("B9A8A75E324D2312AD09F80300012345", lfdi, []MirrorReadingDefinition{oldReading}))
	oldReporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/old", MRID: "B9A8A75E324D2312AD09F80300012345"})
	oldReporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	oldReporter.bufferReadings(models.MirrorMeterReading{MRID: "buffered"})
	cached.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName] = oldReporter
	if err := cached.SaveMirrorTelemetryCache(cacheDir); err != nil {
		t.Fatal(err)
	}

	restored := NewState()
	if err := ConfigureDefaultMirrorUsagePointReporters(restored, lfdi, "12345"); err != nil {
		t.Fatal(err)
	}
	ok, err := restored.LoadMirrorTelemetryCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cache should load")
	}
	site := restored.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName]
	if site == nil {
		t.Fatal("site reporter missing")
	}
	if site.mup == nil || site.mup.Href != "/mup/old" {
		t.Fatalf("restored MUP = %#v", site.mup)
	}
	if len(site.samples) != 1 || site.samples[0].Values["realPower"] != 100 {
		t.Fatalf("restored samples = %#v", site.samples)
	}
	if len(site.buffer) != 1 || site.buffer[0].MRID != "buffered" {
		t.Fatalf("restored buffer = %#v", site.buffer)
	}
	if !site.NeedsRebuild() {
		t.Fatal("migrated reporter should rebuild MUP definitions before posting")
	}
	if len(site.config.Readings) != 4 {
		t.Fatalf("new default readings were not retained: %#v", site.config.Readings)
	}
}

func TestMirrorUsagePointReporterRestoreRejectsIncompatibleReadingMigration(t *testing.T) {
	oldReporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{{
		Key:         "customOld",
		MRID:        "custom-old",
		Description: "Custom Old",
		ReadingType: models.ReadingType{
			Commodity:     "1",
			Kind:          "37",
			DataQualifier: "2",
			FlowDirection: "1",
			Phase:         "0",
			UOM:           "38",
		},
	}}))
	oldReporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/old", MRID: "mup-site"})
	snapshot := oldReporter.Snapshot()

	current := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{{
		Key:         "customNew",
		MRID:        "custom-new",
		Description: "Custom New",
		ReadingType: models.ReadingType{
			Commodity:     "1",
			Kind:          "37",
			DataQualifier: "2",
			FlowDirection: "1",
			Phase:         "0",
			UOM:           "38",
		},
	}}))
	if current.Restore(snapshot) {
		t.Fatal("incompatible reading migration restored unexpectedly")
	}
	if current.mup != nil {
		t.Fatalf("current reporter mutated: %#v", current.mup)
	}
}

func TestStateMirrorTelemetryCacheSkipsMismatchedReporterIdentity(t *testing.T) {
	cacheDir := t.TempDir()
	cached := NewState()
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi-a", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/wrong-device", MRID: "mup-site"})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	cached.MirrorUsagePointReporters["site"] = reporter
	if err := cached.SaveMirrorTelemetryCache(cacheDir); err != nil {
		t.Fatal(err)
	}

	restored := NewState()
	restored.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi-b", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	ok, err := restored.LoadMirrorTelemetryCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cache file should have loaded even when reporter identity is skipped")
	}
	site := restored.MirrorUsagePointReporters["site"]
	if site.mup != nil || len(site.samples) != 0 || !site.NeedsRebuild() {
		t.Fatalf("mismatched cache restored unexpectedly: mup=%#v samples=%#v needsRebuild=%v", site.mup, site.samples, site.NeedsRebuild())
	}
}

func assertDefaultReadingDefinitions(t *testing.T, definitions []MirrorReadingDefinition, want map[string]models.ReadingType) {
	t.Helper()
	if len(definitions) != len(want) {
		t.Fatalf("definition count = %d, want %d: %#v", len(definitions), len(want), definitions)
	}
	seen := map[string]MirrorReadingDefinition{}
	for _, definition := range definitions {
		seen[definition.Key] = definition
	}
	for key, wantType := range want {
		definition, ok := seen[key]
		if !ok {
			t.Fatalf("missing reading key %s in %#v", key, definitions)
		}
		if definition.MRID == "" ||
			definition.Description == "" ||
			definition.ReadingType.FlowDirection != wantType.FlowDirection ||
			definition.ReadingType.UOM != wantType.UOM ||
			definition.ReadingType.Commodity != "1" ||
			definition.ReadingType.Kind != "37" ||
			definition.ReadingType.DataQualifier != "2" ||
			definition.ReadingType.Phase != "0" {
			t.Fatalf("definition %s = %#v", key, definition)
		}
	}
}

func realPowerReadingDefinition() MirrorReadingDefinition {
	return MirrorReadingDefinition{
		Key:         "realPower",
		MRID:        "real-power",
		Description: "Average Real Power",
		ReadingType: models.ReadingType{
			Commodity:            "1",
			Kind:                 "37",
			DataQualifier:        "2",
			FlowDirection:        "1",
			Phase:                "0",
			PowerOfTenMultiplier: 0,
			UOM:                  "38",
		},
	}
}
