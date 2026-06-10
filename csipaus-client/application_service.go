package csipaus

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

var ErrApplicationServiceRunnerMissing = errors.New("csipaus application runner missing")

type ApplicationServiceOptions struct {
	Runner   *ApplicationRunner
	BasePath string
	Context  context.Context
	Now      func() time.Time
}

type ApplicationService struct {
	runner *ApplicationRunner
	base   string
	ctx    context.Context
	cancel context.CancelFunc
	now    func() time.Time
}

type ApplicationServiceCommandResponse struct {
	Status ApplicationStatusSnapshot `json:"status"`
}

type ApplicationServiceAcceptedResponse struct {
	Accepted bool `json:"accepted"`
}

type ApplicationServiceTelemetryRequest struct {
	Samples []TelemetrySample `json:"samples"`
}

type ApplicationServiceStepResponse struct {
	Status ApplicationStatusSnapshot         `json:"status"`
	Step   ApplicationServiceStepResultView  `json:"step"`
	Output ApplicationOutputResult           `json:"output"`
	Errors []ApplicationServiceErrorSnapshot `json:"errors,omitempty"`
}

type ApplicationServiceStepResultView struct {
	Time                      time.Time                      `json:"time"`
	DiscoveryRefreshed        bool                           `json:"discoveryRefreshed"`
	NextDiscoveryAt           *time.Time                     `json:"nextDiscoveryAt,omitempty"`
	ResourcePollersConfigured []string                       `json:"resourcePollersConfigured,omitempty"`
	ActiveControlLimit        ActiveControlLimitSnapshot     `json:"activeControlLimit"`
	InverterConfiguration     *InverterConfiguration         `json:"inverterConfiguration,omitempty"`
	Errors                    []ApplicationStepErrorSnapshot `json:"errors,omitempty"`
}

type ApplicationServiceControlScheduleView struct {
	ControlType             ControlType             `json:"controlType"`
	MRID                    string                  `json:"mRID"`
	DERControlBase          models.DERControlBase   `json:"derControlBase"`
	ResponseRequired        models.ResponseRequired `json:"responseRequired"`
	ReplyToHref             string                  `json:"replyToHref,omitempty"`
	StartInclusive          time.Time               `json:"startInclusive"`
	EndExclusive            time.Time               `json:"endExclusive"`
	RandomizeStart          *int                    `json:"randomizeStart,omitempty"`
	RandomizeDuration       *int                    `json:"randomizeDuration,omitempty"`
	EffectiveStartInclusive time.Time               `json:"effectiveStartInclusive"`
	EffectiveEndExclusive   time.Time               `json:"effectiveEndExclusive"`
	Active                  bool                    `json:"active"`
	Program                 models.DERProgram       `json:"program"`
	Control                 models.DERControl       `json:"control"`
}

type ApplicationServiceErrorSnapshot struct {
	Stage string `json:"stage"`
	Error string `json:"error"`
}

func NewApplicationService(opts ApplicationServiceOptions) (*ApplicationService, error) {
	if opts.Runner == nil {
		return nil, ErrApplicationServiceRunnerMissing
	}
	base := strings.TrimRight(opts.BasePath, "/")
	if base == "" {
		base = "/"
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	return &ApplicationService{
		runner: opts.Runner,
		base:   base,
		ctx:    ctx,
		cancel: cancel,
		now:    opts.Now,
	}, nil
}

func (s *ApplicationService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.runner == nil {
		writeServiceError(w, http.StatusServiceUnavailable, ErrApplicationServiceRunnerMissing)
		return
	}
	route := s.route(r.URL.Path)
	if strings.HasPrefix(route, "/telemetry/") {
		s.handleTelemetry(w, r, strings.TrimPrefix(route, "/telemetry/"))
		return
	}
	if strings.HasPrefix(route, "/schedules/") {
		s.handleSchedule(w, r, strings.TrimPrefix(route, "/schedules/"))
		return
	}
	switch route {
	case "/status":
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		writeServiceJSON(w, http.StatusOK, s.status())
	case "/samples/site":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		var sample SiteSample
		if !decodeServiceJSON(w, r, &sample) {
			return
		}
		s.runner.State().SetSiteSample(sample)
		writeServiceJSON(w, http.StatusAccepted, ApplicationServiceAcceptedResponse{Accepted: true})
	case "/samples/der":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		var sample DERSample
		if !decodeServiceJSON(w, r, &sample) {
			return
		}
		s.runner.State().SetDERSample(sample)
		writeServiceJSON(w, http.StatusAccepted, ApplicationServiceAcceptedResponse{Accepted: true})
	case "/active-limit":
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		writeServiceJSON(w, http.StatusOK, s.status().ActiveControlLimit)
	case "/exportLimitSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModExpLimW))
	case "/generationLimitSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModGenLimW))
	case "/importLimitSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModImpLimW))
	case "/loadLimitSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModLoadLimW))
	case "/connectionSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModConnect))
	case "/energizeSchedule":
		s.handleSchedule(w, r, string(ControlTypeOpModEnergize))
	case "/run-once":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		result := s.runner.RunOnce(r.Context())
		response := s.stepResponse(result)
		if result.Err() != nil {
			writeServiceJSON(w, http.StatusInternalServerError, response)
			return
		}
		writeServiceJSON(w, http.StatusOK, response)
	case "/start":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		if err := s.runner.Start(s.ctx); err != nil {
			writeServiceError(w, http.StatusConflict, err)
			return
		}
		writeServiceJSON(w, http.StatusOK, ApplicationServiceCommandResponse{Status: s.status()})
	case "/stop":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		if err := s.runner.Stop(); err != nil {
			writeServiceError(w, http.StatusConflict, err)
			return
		}
		writeServiceJSON(w, http.StatusOK, ApplicationServiceCommandResponse{Status: s.status()})
	default:
		http.NotFound(w, r)
	}
}

func (s *ApplicationService) handleTelemetry(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") {
		writeServiceError(w, http.StatusBadRequest, errors.New("telemetry reporter name is required"))
		return
	}
	var request ApplicationServiceTelemetryRequest
	if !decodeServiceJSON(w, r, &request) {
		return
	}
	if len(request.Samples) == 0 {
		writeServiceError(w, http.StatusBadRequest, errors.New("telemetry samples are required"))
		return
	}
	s.runner.State().AddTelemetrySamples(name, request.Samples)
	writeServiceJSON(w, http.StatusAccepted, ApplicationServiceAcceptedResponse{Accepted: true})
}

func (s *ApplicationService) handleSchedule(w http.ResponseWriter, r *http.Request, controlTypeName string) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	controlType, ok := parseApplicationServiceControlType(controlTypeName)
	if !ok {
		writeServiceError(w, http.StatusBadRequest, errors.New("unsupported control type"))
		return
	}
	writeServiceJSON(w, http.StatusOK, s.schedule(controlType))
}

func (s *ApplicationService) Close() error {
	if s == nil {
		return nil
	}
	s.cancel()
	return s.runner.Stop()
}

func (s *ApplicationService) status() ApplicationStatusSnapshot {
	state := s.runner.State()
	if state != nil && state.ApplicationStatus != nil {
		return *state.ApplicationStatus
	}
	return NewApplicationStatusSnapshot(s.currentTime(), ApplicationStepResult{}, state)
}

func (s *ApplicationService) schedule(controlType ControlType) []ApplicationServiceControlScheduleView {
	state := s.runner.State()
	if state == nil {
		return nil
	}
	schedules := state.ControlSchedules(controlType)
	active := state.SchedulerState(controlType).ActiveSchedule
	out := make([]ApplicationServiceControlScheduleView, 0, len(schedules))
	for _, schedule := range schedules {
		out = append(out, applicationServiceControlScheduleView(controlType, schedule, active))
	}
	return out
}

func (s *ApplicationService) stepResponse(result ApplicationRunnerStepResult) ApplicationServiceStepResponse {
	return ApplicationServiceStepResponse{
		Status: s.status(),
		Step:   applicationServiceStepResultView(result),
		Output: result.Output,
		Errors: applicationServiceErrors(result),
	}
}

func (s *ApplicationService) route(path string) string {
	if s.base == "/" {
		if path == "" {
			return "/"
		}
		return path
	}
	if path == s.base {
		return "/"
	}
	if !strings.HasPrefix(path, s.base+"/") {
		return ""
	}
	return strings.TrimPrefix(path, s.base)
}

func (s *ApplicationService) currentTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func applicationServiceErrors(result ApplicationRunnerStepResult) []ApplicationServiceErrorSnapshot {
	out := []ApplicationServiceErrorSnapshot{}
	if result.StepErr != nil {
		out = append(out, ApplicationServiceErrorSnapshot{Stage: "step", Error: result.StepErr.Error()})
	}
	if result.OutErr != nil {
		out = append(out, ApplicationServiceErrorSnapshot{Stage: "output", Error: result.OutErr.Error()})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func applicationServiceStepResultView(result ApplicationRunnerStepResult) ApplicationServiceStepResultView {
	view := ApplicationServiceStepResultView{
		Time:                      result.Time,
		DiscoveryRefreshed:        result.Step.DiscoveryRefreshed,
		NextDiscoveryAt:           cloneNonZeroTime(result.Step.NextDiscoveryAt),
		ResourcePollersConfigured: append([]string(nil), result.Step.ResourcePollersConfigured...),
		InverterConfiguration:     cloneInverterConfiguration(result.Step.InverterConfiguration),
		Errors:                    applicationStepErrorSnapshots(result.Step.Errors),
	}
	if result.Step.Control != nil {
		view.ActiveControlLimit = result.Step.Control.ActiveLimitSnapshot
	}
	return view
}

func applicationServiceControlScheduleView(controlType ControlType, schedule ControlSchedule, active *ControlSchedule) ApplicationServiceControlScheduleView {
	return ApplicationServiceControlScheduleView{
		ControlType:             controlType,
		MRID:                    schedule.MRID,
		DERControlBase:          schedule.DERControlBase,
		ResponseRequired:        schedule.ResponseRequired,
		ReplyToHref:             schedule.ReplyToHref,
		StartInclusive:          schedule.StartInclusive,
		EndExclusive:            schedule.EndExclusive,
		RandomizeStart:          clonePtr(schedule.RandomizeStart),
		RandomizeDuration:       clonePtr(schedule.RandomizeDuration),
		EffectiveStartInclusive: schedule.EffectiveStartInclusive,
		EffectiveEndExclusive:   schedule.EffectiveEndExclusive,
		Active:                  sameActiveSchedule(&schedule, active),
		Program:                 schedule.Program,
		Control:                 schedule.Control,
	}
}

func parseApplicationServiceControlType(value string) (ControlType, bool) {
	switch ControlType(strings.TrimSpace(value)) {
	case ControlTypeOpModExpLimW:
		return ControlTypeOpModExpLimW, true
	case ControlTypeOpModImpLimW:
		return ControlTypeOpModImpLimW, true
	case ControlTypeOpModGenLimW:
		return ControlTypeOpModGenLimW, true
	case ControlTypeOpModLoadLimW:
		return ControlTypeOpModLoadLimW, true
	case ControlTypeOpModConnect:
		return ControlTypeOpModConnect, true
	case ControlTypeOpModEnergize:
		return ControlTypeOpModEnergize, true
	default:
		return "", false
	}
}

func writeMethodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeServiceError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
}

func writeServiceError(w http.ResponseWriter, status int, err error) {
	writeServiceJSON(w, status, map[string]string{"error": errorString(err)})
}

func decodeServiceJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(out); err != nil {
		writeServiceError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func writeServiceJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
