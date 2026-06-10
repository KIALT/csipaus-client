package csipaus

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestNewUtilityVPPApplicationStepOptionsEnablesFullProtocolInteraction(t *testing.T) {
	exportLimit := 5000.0
	inverterOptions := &InverterControlOptions{NameplateMaxW: 10000, MaxInvertersCount: 2}
	resourcePollerOptions := &SEP2ResourcePollerOptions{Start: false, PollUnit: time.Hour}
	step := NewUtilityVPPApplicationStepOptions(UtilityVPPApplicationOptions{
		DeviceCapabilityHref:    "/dcap",
		ConnectionPointID:       "NMI123",
		DiscoveryCacheDir:       "/tmp/discovery",
		MirrorTelemetryCacheDir: "/tmp/mirror",
		FixedDefaultLimits:      FixedDefaultLimits{ExportLimitWatts: &exportLimit},
		ResponseRetryDelay:      time.Millisecond,
		InverterControlOptions:  inverterOptions,
		ResourcePollerOptions:   resourcePollerOptions,
	})
	if !step.AutoRefreshDiscovery ||
		!step.ConfigureResourcePollers ||
		!step.ReportDERResources ||
		!step.FlushMirrorTelemetry ||
		!step.LoadMirrorTelemetryCache {
		t.Fatalf("step flags = %#v", step)
	}
	if step.DeviceCapabilityHref != "/dcap" ||
		!step.DiscoveryOptions.RegisterEndDevice ||
		!step.DiscoveryOptions.PutConnectionPoint ||
		step.DiscoveryOptions.ConnectionPointID != "NMI123" ||
		step.DiscoveryOptions.CacheDir != "/tmp/discovery" ||
		step.MirrorTelemetryCacheDir != "/tmp/mirror" ||
		step.ControlOptions.FixedDefaultLimits.ExportLimitWatts == nil ||
		*step.ControlOptions.FixedDefaultLimits.ExportLimitWatts != 5000 ||
		step.ControlOptions.ResponseRetryDelay != time.Millisecond ||
		!step.ControlOptions.ResponseRetryUntilDeadline ||
		step.InverterControlOptions == nil ||
		step.InverterControlOptions.NameplateMaxW != 10000 ||
		step.ResourcePollerOptions != resourcePollerOptions {
		t.Fatalf("step = %#v", step)
	}
	inverterOptions.NameplateMaxW = 1
	if step.InverterControlOptions.NameplateMaxW != 10000 {
		t.Fatal("inverter control options were not cloned")
	}
}

func TestNewUtilityVPPApplicationRunnerConfiguresStateAndReporters(t *testing.T) {
	client, err := NewClient(ClientOptions{
		BaseURL: "https://example.invalid/dcap",
		PEN:     "12345",
		Identifiers: CertificateIdentifiers{
			LFDI: "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E",
			SFDI: "167261211391",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	runner, err := NewUtilityVPPApplicationRunner(UtilityVPPApplicationOptions{
		Client:               client,
		State:                state,
		DeviceCapabilityHref: "/dcap",
		ConnectionPointID:    "NMI123",
		Interval:             time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.State() != state || runner.client != client || runner.opts.Interval != time.Minute {
		t.Fatalf("runner = %#v", runner)
	}
	if !runner.opts.StepOptions.AutoRefreshDiscovery ||
		!runner.opts.StepOptions.DiscoveryOptions.RegisterEndDevice ||
		runner.opts.StepOptions.DiscoveryOptions.ConnectionPointID != "NMI123" {
		t.Fatalf("step options = %#v", runner.opts.StepOptions)
	}
	site := state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName]
	if site == nil {
		t.Fatalf("reporters = %#v", state.MirrorUsagePointReporters)
	}
	if definition := site.MirrorUsagePointDefinition(); definition.MRID != "B9A8A75E324D2312AD09F80300012345" || definition.RoleFlags != models.RoleFlagsIsMirror|models.RoleFlagsIsPremisesAggregationPoint {
		t.Fatalf("site reporter definition = %#v", definition)
	}
}

func TestNewUtilityVPPApplicationRunnerFromFilesBuildsFullProtocolRunner(t *testing.T) {
	files := writeMTLSClientFiles(t)
	var mirrorCreateCalls int
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
			t.Fatalf("peer certificates = %#v", r.TLS)
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns" pollRate="60"><EndDeviceListLink href="/edev" all="1"/><MirrorUsagePointListLink href="/mup" all="0"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><LFDI>` + files.clientIdentifiers.LFDI + `</LFDI><enabled>true</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		case "/mup":
			if r.Method != http.MethodPost {
				t.Fatalf("request = %s %s", r.Method, r.URL.Path)
			}
			mirrorCreateCalls++
			w.Header().Set("Location", "/mup/"+strconv.Itoa(mirrorCreateCalls))
			w.WriteHeader(http.StatusCreated)
		case "/mup/1", "/mup/2":
			_, _ = w.Write([]byte(`<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="` + r.URL.Path + `"><mRID>created</mRID><description>Created</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>` + files.clientIdentifiers.LFDI + `</deviceLFDI><postRate>60</postRate></MirrorUsagePoint>`))
		default:
			http.NotFound(w, r)
		}
	}))
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{files.serverCert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    files.rootPool,
		MinVersion:   tls.VersionTLS12,
	}
	server.StartTLS()
	defer server.Close()

	state := NewState()
	runner, err := NewUtilityVPPApplicationRunnerFromFiles(UtilityVPPApplicationFileOptions{
		ClientOptions: FileClientOptions{
			BaseURL:   server.URL + "/dcap",
			CertPath:  files.clientCertPath,
			KeyPath:   files.clientKeyPath,
			RootCAPEM: files.rootCAPEM,
			PEN:       "12345",
			Retry:     RetryOptions{Disable: true},
		},
		ApplicationOptions: UtilityVPPApplicationOptions{
			State:                state,
			DeviceCapabilityHref: "/dcap",
			Now:                  func() time.Time { return time.Unix(1000, 0).UTC() },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPEN := NormalizePEN("12345")
	if runner.client == nil || runner.client.LFDI != files.clientIdentifiers.LFDI || runner.client.PEN != wantPEN {
		t.Fatalf("runner client = %#v", runner.client)
	}
	result := runner.RunOnce(context.Background())
	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if !result.Step.DiscoveryRefreshed || state.DeviceCapability.MirrorUsagePointLink.Href != "/mup" {
		t.Fatalf("discovery result = %#v state=%#v", result.Step, state.DeviceCapability)
	}
	if mirrorCreateCalls != 2 {
		t.Fatalf("mirror create calls = %d", mirrorCreateCalls)
	}
	if state.ApplicationStatus == nil ||
		state.ApplicationStatus.Protocol.DeviceCapability.MirrorUsagePointListHref != "/mup" ||
		len(state.ApplicationStatus.Protocol.MirrorReporters) != 2 {
		t.Fatalf("application status = %#v", state.ApplicationStatus)
	}
}

func TestNewUtilityVPPApplicationRunnerPreservesExistingReporterState(t *testing.T) {
	const lfdi = "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E"
	client, err := NewClient(ClientOptions{
		BaseURL:     "https://example.invalid/dcap",
		PEN:         "12345",
		Identifiers: CertificateIdentifiers{LFDI: lfdi},
	})
	if err != nil {
		t.Fatal(err)
	}
	siteReadings, err := DefaultSiteMirrorReadingDefinitions("12345")
	if err != nil {
		t.Fatal(err)
	}
	site := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("B9A8A75E324D2312AD09F80300012345", lfdi, siteReadings))
	site.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/existing", MRID: "B9A8A75E324D2312AD09F80300012345"})
	site.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	site.bufferReadings(models.MirrorMeterReading{MRID: "buffered"})
	state := NewState()
	state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName] = site

	if _, err := NewUtilityVPPApplicationRunner(UtilityVPPApplicationOptions{Client: client, State: state}); err != nil {
		t.Fatal(err)
	}
	if state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName] != site {
		t.Fatal("existing site reporter was replaced")
	}
	snapshot := site.Snapshot()
	if snapshot.MirrorUsagePoint == nil ||
		snapshot.MirrorUsagePoint.Href != "/mup/existing" ||
		len(snapshot.Samples) != 1 ||
		len(snapshot.Buffer) != 1 ||
		site.NeedsRebuild() {
		t.Fatalf("site reporter runtime state was not preserved: %#v", snapshot)
	}
	if state.MirrorUsagePointReporters[DefaultDERMirrorUsagePointReporterName] == nil {
		t.Fatal("missing default DER reporter")
	}
}

func TestNewUtilityVPPApplicationRunnerRejectsConflictingDefaultReporter(t *testing.T) {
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
	state := NewState()
	state.MirrorUsagePointReporters[DefaultSiteMirrorUsagePointReporterName] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("custom-site", client.LFDI, nil))
	if _, err := NewUtilityVPPApplicationRunner(UtilityVPPApplicationOptions{Client: client, State: state}); !errors.Is(err, ErrMirrorUsagePointReporterConflict) {
		t.Fatalf("conflict err = %v", err)
	}
}

func TestNewUtilityVPPApplicationRunnerRequiresClientAndPEN(t *testing.T) {
	if _, err := NewUtilityVPPApplicationRunner(UtilityVPPApplicationOptions{}); !errors.Is(err, ErrClientMissing) {
		t.Fatalf("missing client err = %v", err)
	}
	client, err := NewClient(ClientOptions{
		BaseURL: "https://example.invalid/dcap",
		Identifiers: CertificateIdentifiers{
			LFDI: "B9A8A75E324D2312AD09F8DAF9C1295A3CE4142E",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewUtilityVPPApplicationRunner(UtilityVPPApplicationOptions{Client: client}); !errors.Is(err, ErrPENMissing) {
		t.Fatalf("missing PEN err = %v", err)
	}
}
