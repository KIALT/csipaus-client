package csipaus

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestApplicationServiceStatusAndActiveLimit(t *testing.T) {
	state := NewState()
	state.ApplicationStatus = &ApplicationStatusSnapshot{
		Time: time.Unix(1000, 0).UTC(),
		ActiveControlLimit: ActiveControlLimitSnapshot{
			OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 1500},
		},
		Runner: ApplicationRunnerState{StepCount: 3},
	}
	service := newTestApplicationService(t, NewApplicationRunner(ApplicationRunnerOptions{State: state}))

	statusResp := httptest.NewRecorder()
	service.ServeHTTP(statusResp, httptest.NewRequest(http.MethodGet, "/api/csipAus/status", nil))
	if statusResp.Code != http.StatusOK {
		t.Fatalf("status code = %d body=%s", statusResp.Code, statusResp.Body.String())
	}
	var status ApplicationStatusSnapshot
	decodeServiceResponse(t, statusResp, &status)
	if status.Runner.StepCount != 3 || status.ActiveControlLimit.OpModExpLimW.Value != 1500 {
		t.Fatalf("status = %#v", status)
	}

	limitResp := httptest.NewRecorder()
	service.ServeHTTP(limitResp, httptest.NewRequest(http.MethodGet, "/api/csipAus/active-limit", nil))
	if limitResp.Code != http.StatusOK {
		t.Fatalf("limit code = %d body=%s", limitResp.Code, limitResp.Body.String())
	}
	var active ActiveControlLimitSnapshot
	decodeServiceResponse(t, limitResp, &active)
	if active.OpModExpLimW == nil || active.OpModExpLimW.Value != 1500 {
		t.Fatalf("active limit = %#v", active)
	}
}

func TestApplicationServiceRunOnce(t *testing.T) {
	exportLimit := 900.0
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: NewState(),
		StepOptions: ApplicationStepOptions{
			ControlOptions: ControlProcessingOptions{
				FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
			},
		},
		Now: func() time.Time { return time.Unix(1000, 0).UTC() },
	})
	service := newTestApplicationService(t, runner)

	resp := httptest.NewRecorder()
	service.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/csipAus/run-once", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("run-once code = %d body=%s", resp.Code, resp.Body.String())
	}
	var body ApplicationServiceStepResponse
	decodeServiceResponse(t, resp, &body)
	if body.Status.Runner.StepCount != 1 {
		t.Fatalf("status runner = %#v", body.Status.Runner)
	}
	if body.Status.ActiveControlLimit.OpModExpLimW == nil || body.Status.ActiveControlLimit.OpModExpLimW.Value != 900 {
		t.Fatalf("status active limit = %#v", body.Status.ActiveControlLimit)
	}
	if len(body.Errors) != 0 {
		t.Fatalf("errors = %#v", body.Errors)
	}
}

func TestApplicationServiceSchedules(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	limitControl := control("limit", now.Add(-time.Second).Unix(), 60, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1500},
	})
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: NewState(),
		StepOptions: ApplicationStepOptions{
			ControlOptions: ControlProcessingOptions{
				ProgramControls: []ProgramControls{{
					Program:  program("program-1", 0),
					Controls: []models.DERControl{limitControl},
				}},
			},
		},
		Now: func() time.Time { return now },
	})
	service := newTestApplicationService(t, runner)

	runResp := httptest.NewRecorder()
	service.ServeHTTP(runResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/run-once", nil))
	if runResp.Code != http.StatusOK {
		t.Fatalf("run-once code = %d body=%s", runResp.Code, runResp.Body.String())
	}
	assertScheduleResponse(t, service, "/api/csipAus/exportLimitSchedule")
	assertScheduleResponse(t, service, "/api/csipAus/schedules/opModExpLimW")

	badResp := httptest.NewRecorder()
	service.ServeHTTP(badResp, httptest.NewRequest(http.MethodGet, "/api/csipAus/schedules/notAControl", nil))
	if badResp.Code != http.StatusBadRequest {
		t.Fatalf("bad schedule code = %d body=%s", badResp.Code, badResp.Body.String())
	}
	methodResp := httptest.NewRecorder()
	service.ServeHTTP(methodResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/exportLimitSchedule", nil))
	if methodResp.Code != http.StatusMethodNotAllowed || methodResp.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("method response = %d headers=%#v body=%s", methodResp.Code, methodResp.Header(), methodResp.Body.String())
	}
}

func TestApplicationServiceStepViewIncludesResourcePollersConfigured(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	view := applicationServiceStepResultView(ApplicationRunnerStepResult{
		Time: now,
		Step: ApplicationStepResult{
			DiscoveryRefreshed:        true,
			NextDiscoveryAt:           now.Add(time.Minute),
			ResourcePollersConfigured: []string{"time", "registration"},
		},
	})
	if !view.DiscoveryRefreshed || view.NextDiscoveryAt == nil || !view.NextDiscoveryAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("view discovery = %#v", view)
	}
	if !reflect.DeepEqual(view.ResourcePollersConfigured, []string{"time", "registration"}) {
		t.Fatalf("ResourcePollersConfigured = %#v", view.ResourcePollersConfigured)
	}
}

func TestApplicationServiceSampleInputsFeedNextRunOnce(t *testing.T) {
	state := NewState()
	state.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	state.MirrorUsagePointReporters["der"] = NewMirrorUsagePointReporter(NewDERMirrorUsagePointConfig("der", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	state.MirrorUsagePointReporters["custom"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("custom", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	exportLimit := 5000.0
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: state,
		StepOptions: ApplicationStepOptions{
			ControlOptions: ControlProcessingOptions{
				FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
			},
			InverterControlOptions: &InverterControlOptions{
				NameplateMaxW:     10000,
				MaxInvertersCount: 2,
			},
		},
		Now: func() time.Time { return time.Unix(1000, 0).UTC() },
	})
	service := newTestApplicationService(t, runner)

	postServiceJSON(t, service, "/api/csipAus/samples/site", `{"time":"1970-01-01T00:16:39Z","realPowerWatts":-7000}`)
	postServiceJSON(t, service, "/api/csipAus/samples/der", `{"time":"1970-01-01T00:16:39Z","realPowerWatts":8000,"stateOfChargePercent":70}`)
	postServiceJSON(t, service, "/api/csipAus/telemetry/custom", `{"samples":[{"time":"1970-01-01T00:16:39Z","values":{"realPower":123}}]}`)

	firstResp := httptest.NewRecorder()
	service.ServeHTTP(firstResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/run-once", nil))
	if firstResp.Code != http.StatusOK {
		t.Fatalf("first run-once code = %d body=%s", firstResp.Code, firstResp.Body.String())
	}
	var first ApplicationServiceStepResponse
	decodeServiceResponse(t, firstResp, &first)
	if first.Status.InverterConfiguration == nil ||
		first.Status.InverterConfiguration.TargetSolarWatts != 6000 ||
		first.Status.InverterConfiguration.TargetSolarPowerRatio != 0.6 {
		t.Fatalf("inverter configuration = %#v", first.Status.InverterConfiguration)
	}
	if first.Status.TelemetrySamplesAdded["site"] != 1 ||
		first.Status.TelemetrySamplesAdded["der"] != 1 ||
		first.Status.TelemetrySamplesAdded["custom"] != 1 {
		t.Fatalf("telemetry counts = %#v", first.Status.TelemetrySamplesAdded)
	}
	if state.DERStatus == nil || state.DERStatus.StateOfChargeStatus == nil || state.DERStatus.StateOfChargeStatus.Value != 70 {
		t.Fatalf("DERStatus = %#v", state.DERStatus)
	}
	if samples := state.MirrorUsagePointReporters["site"].Snapshot().Samples; len(samples) != 1 || samples[0].Values["realPower"] != -7000 {
		t.Fatalf("site reporter samples = %#v", samples)
	}

	secondResp := httptest.NewRecorder()
	service.ServeHTTP(secondResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/run-once", nil))
	if secondResp.Code != http.StatusOK {
		t.Fatalf("second run-once code = %d body=%s", secondResp.Code, secondResp.Body.String())
	}
	var second ApplicationServiceStepResponse
	decodeServiceResponse(t, secondResp, &second)
	if second.Status.InverterConfiguration == nil || second.Status.InverterConfiguration.TargetSolarWatts != 6000 {
		t.Fatalf("second inverter configuration = %#v", second.Status.InverterConfiguration)
	}
	if len(second.Status.TelemetrySamplesAdded) != 0 {
		t.Fatalf("telemetry should not be re-added without new samples: %#v", second.Status.TelemetrySamplesAdded)
	}
}

func TestApplicationServiceRunOnceReportsStepError(t *testing.T) {
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: NewState(),
		StepOptions: ApplicationStepOptions{
			ReportDERResources: true,
		},
	})
	service := newTestApplicationService(t, runner)

	resp := httptest.NewRecorder()
	service.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/csipAus/run-once", nil))
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("run-once code = %d body=%s", resp.Code, resp.Body.String())
	}
	var body ApplicationServiceStepResponse
	decodeServiceResponse(t, resp, &body)
	if len(body.Errors) != 1 || body.Errors[0].Stage != "step" || body.Errors[0].Error != ErrClientMissing.Error() {
		t.Fatalf("errors = %#v", body.Errors)
	}
	if len(body.Status.Errors) != 1 || body.Status.Errors[0].Stage != "derResources" {
		t.Fatalf("status errors = %#v", body.Status.Errors)
	}
}

func TestApplicationServiceStartStop(t *testing.T) {
	state := NewState()
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State:    state,
		Interval: time.Hour,
	})
	service := newTestApplicationService(t, runner)

	startResp := httptest.NewRecorder()
	service.ServeHTTP(startResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/start", nil))
	if startResp.Code != http.StatusOK {
		t.Fatalf("start code = %d body=%s", startResp.Code, startResp.Body.String())
	}
	var started ApplicationServiceCommandResponse
	decodeServiceResponse(t, startResp, &started)
	if !started.Status.Runner.Running {
		t.Fatalf("started status = %#v", started.Status.Runner)
	}

	conflictResp := httptest.NewRecorder()
	service.ServeHTTP(conflictResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/start", nil))
	if conflictResp.Code != http.StatusConflict {
		t.Fatalf("conflict code = %d body=%s", conflictResp.Code, conflictResp.Body.String())
	}

	stopResp := httptest.NewRecorder()
	service.ServeHTTP(stopResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/stop", nil))
	if stopResp.Code != http.StatusOK {
		t.Fatalf("stop code = %d body=%s", stopResp.Code, stopResp.Body.String())
	}
	var stopped ApplicationServiceCommandResponse
	decodeServiceResponse(t, stopResp, &stopped)
	if stopped.Status.Runner.Running {
		t.Fatalf("stopped status = %#v", stopped.Status.Runner)
	}
}

func TestApplicationServiceHTTPErrors(t *testing.T) {
	service := newTestApplicationService(t, NewApplicationRunner(ApplicationRunnerOptions{State: NewState()}))
	methodResp := httptest.NewRecorder()
	service.ServeHTTP(methodResp, httptest.NewRequest(http.MethodGet, "/api/csipAus/start", nil))
	if methodResp.Code != http.StatusMethodNotAllowed || methodResp.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("method response = %d headers=%#v body=%s", methodResp.Code, methodResp.Header(), methodResp.Body.String())
	}
	notFoundResp := httptest.NewRecorder()
	service.ServeHTTP(notFoundResp, httptest.NewRequest(http.MethodGet, "/api/csipAus/missing", nil))
	if notFoundResp.Code != http.StatusNotFound {
		t.Fatalf("not found response = %d body=%s", notFoundResp.Code, notFoundResp.Body.String())
	}
	badJSONResp := httptest.NewRecorder()
	service.ServeHTTP(badJSONResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/samples/site", bytes.NewBufferString("{")))
	if badJSONResp.Code != http.StatusBadRequest {
		t.Fatalf("bad json response = %d body=%s", badJSONResp.Code, badJSONResp.Body.String())
	}
	badTelemetryResp := httptest.NewRecorder()
	service.ServeHTTP(badTelemetryResp, httptest.NewRequest(http.MethodPost, "/api/csipAus/telemetry/", bytes.NewBufferString(`{"samples":[]}`)))
	if badTelemetryResp.Code != http.StatusBadRequest {
		t.Fatalf("bad telemetry response = %d body=%s", badTelemetryResp.Code, badTelemetryResp.Body.String())
	}
}

func newTestApplicationService(t *testing.T, runner *ApplicationRunner) *ApplicationService {
	t.Helper()
	service, err := NewApplicationService(ApplicationServiceOptions{
		Runner:   runner,
		BasePath: "/api/csipAus",
		Now:      func() time.Time { return time.Unix(1000, 0).UTC() },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Fatal(err)
		}
	})
	return service
}

func decodeServiceResponse(t *testing.T, resp *httptest.ResponseRecorder, out any) {
	t.Helper()
	if contentType := resp.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type = %s", contentType)
	}
	decoder := json.NewDecoder(bytes.NewReader(resp.Body.Bytes()))
	if err := decoder.Decode(out); err != nil {
		t.Fatal(err)
	}
}

func assertScheduleResponse(t *testing.T, service *ApplicationService, path string) {
	t.Helper()
	resp := httptest.NewRecorder()
	service.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("%s code = %d body=%s", path, resp.Code, resp.Body.String())
	}
	var schedules []ApplicationServiceControlScheduleView
	decodeServiceResponse(t, resp, &schedules)
	if len(schedules) != 1 {
		t.Fatalf("%s schedules = %#v", path, schedules)
	}
	schedule := schedules[0]
	if schedule.ControlType != ControlTypeOpModExpLimW ||
		schedule.MRID != "limit" ||
		schedule.DERControlBase.OpModExpLimW == nil ||
		schedule.DERControlBase.OpModExpLimW.Value != 1500 ||
		!schedule.Active {
		t.Fatalf("%s schedule = %#v", path, schedule)
	}
}

func postServiceJSON(t *testing.T, service *ApplicationService, path string, body string) {
	t.Helper()
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(resp, req)
	if resp.Code != http.StatusAccepted {
		t.Fatalf("POST %s code = %d body=%s", path, resp.Code, resp.Body.String())
	}
}
