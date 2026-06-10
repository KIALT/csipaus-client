package csipaus

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnsureEndDeviceUsesExistingEnabledLFDI(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	posted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><sFDI>123</sFDI><enabled>1</enabled></EndDevice></EndDeviceList>`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: lfdi, SFDI: "123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	edev, err := EnsureEndDevice(context.Background(), client, "/edev")
	if err != nil {
		t.Fatal(err)
	}
	if edev.Href != "/edev/1" || posted {
		t.Fatalf("edev = %#v posted=%v", edev, posted)
	}
}

func TestEnsureEndDeviceCreatesAndGetsLocationWhenMissing(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	var postBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		case r.Method == http.MethodPost && r.URL.Path == "/edev":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			postBody = string(body)
			w.Header().Set("Location", "/edev/created")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && r.URL.Path == "/edev/created":
			_, _ = w.Write([]byte(`<EndDevice xmlns="urn:ieee:std:2030.5:ns" href="/edev/created"><lFDI>` + lfdi + `</lFDI><sFDI>476530583793</sFDI><enabled>1</enabled></EndDevice>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: lfdi, SFDI: "476530583793"},
	})
	if err != nil {
		t.Fatal(err)
	}
	edev, err := EnsureEndDevice(context.Background(), client, "/edev")
	if err != nil {
		t.Fatal(err)
	}
	if edev.Href != "/edev/created" {
		t.Fatalf("created edev = %#v", edev)
	}
	if !strings.Contains(postBody, `<lFDI>`+lfdi+`</lFDI>`) || !strings.Contains(postBody, `<sFDI>476530583793</sFDI>`) || !strings.Contains(postBody, `<enabled>1</enabled>`) {
		t.Fatalf("post body = %s", postBody)
	}
	if !strings.HasPrefix(postBody, xmlDeclaration) {
		t.Fatalf("post body missing declaration: %s", postBody)
	}
}

func TestRegisterEndDeviceRequiresLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi", SFDI: "sfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = RegisterEndDevice(context.Background(), client, "/edev")
	if err == nil || !strings.Contains(err.Error(), "missing Location") {
		t.Fatalf("err = %v", err)
	}
}

func TestPutConnectionPoint(t *testing.T) {
	var method string
	var path string
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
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
	if err := PutConnectionPoint(context.Background(), client, "/edev/1/cp", "NMI123456"); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || path != "/edev/1/cp" {
		t.Fatalf("request = %s %s", method, path)
	}
	if !strings.HasPrefix(body, xmlDeclaration) ||
		!strings.Contains(body, `<csipaus:ConnectionPoint`) ||
		!strings.Contains(body, `<csipaus:connectionPointId>NMI123456</csipaus:connectionPointId>`) {
		t.Fatalf("body = %s", body)
	}
}

func TestPutConnectionPointRejectsEmptyIDWithoutRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = PutConnectionPoint(context.Background(), client, "/edev/1/cp", " \t")
	if err == nil || !strings.Contains(err.Error(), "connectionPointID is required") {
		t.Fatalf("err = %v", err)
	}
	if requests != 0 {
		t.Fatalf("requests = %d", requests)
	}
}
