package csipaus

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestClientResolveHrefAndHeaders(t *testing.T) {
	var gotAccept string
	var gotContentType string
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		gotContentType = r.Header.Get("Content-Type")
		gotUserAgent = r.Header.Get("User-Agent")
		if r.URL.Path != "/edev" {
			t.Fatalf("path = %s, want /edev", r.URL.Path)
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), UserAgent: "test-agent"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := client.ResolveHref("/edev")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != server.URL+"/edev" {
		t.Fatalf("resolved = %s", resolved)
	}
	var out struct{}
	if err := client.GetXML(context.Background(), "/edev", &out); err != nil {
		t.Fatal(err)
	}
	if gotAccept != sepXMLMediaType {
		t.Fatalf("Accept = %s", gotAccept)
	}
	if gotContentType != sepXMLMediaType {
		t.Fatalf("Content-Type = %s", gotContentType)
	}
	if gotUserAgent != "test-agent" {
		t.Fatalf("User-Agent = %s", gotUserAgent)
	}
}

func TestNewClientFromPEMComputesIdentifiers(t *testing.T) {
	certPEM, keyPEM, der := testCertificatePEM(t)
	client, err := NewClientFromPEM(PEMClientOptions{
		BaseURL: serverURLForClientTest(t),
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	if client.LFDI != fingerprint[:40] {
		t.Fatalf("LFDI = %s, want %s", client.LFDI, fingerprint[:40])
	}
	if client.SFDI == "" {
		t.Fatal("SFDI was not computed")
	}
}

func TestClientPostAndPutXMLMarshalBodyAndHeaders(t *testing.T) {
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != sepXMLMediaType {
			t.Fatalf("Accept = %s", r.Header.Get("Accept"))
		}
		if r.Header.Get("Content-Type") != sepXMLMediaType {
			t.Fatalf("Content-Type = %s", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("User-Agent") != "test-agent" {
			t.Fatalf("User-Agent = %s", r.Header.Get("User-Agent"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		w.Header().Set("Content-Type", sepXMLMediaType)
		w.Header().Set("Location", "/created/1")
		_, _ = w.Write([]byte(`<EndDevice xmlns="urn:ieee:std:2030.5:ns"><lFDI>lfdi</lFDI><sFDI>sfdi</sFDI><enabled>1</enabled></EndDevice>`))
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), UserAgent: "test-agent"})
	if err != nil {
		t.Fatal(err)
	}
	var out models.EndDevice
	resp, err := client.PostXML(context.Background(), "/edev", models.NewConnectionPoint("NMI123"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("Location") != "/created/1" {
		t.Fatalf("Location = %s", resp.Header.Get("Location"))
	}
	if out.LFDI != "lfdi" || out.SFDI != "sfdi" || !out.Enabled {
		t.Fatalf("decoded response = %#v", out)
	}
	if _, err := client.PutXML(context.Background(), "/edev/1/cp", []byte(`<raw/>`), nil); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %#v", requests)
	}
	if !strings.Contains(requests[0], "POST /edev "+xmlDeclaration+"<csipaus:ConnectionPoint") || !strings.Contains(requests[0], "<csipaus:connectionPointId>NMI123</csipaus:connectionPointId>") {
		t.Fatalf("POST request = %s", requests[0])
	}
	if requests[1] != "PUT /edev/1/cp <raw/>" {
		t.Fatalf("PUT request = %s", requests[1])
	}
}

func TestMarshalXMLBodyAddsDeclarationOnlyForMarshaledValues(t *testing.T) {
	body, err := marshalXMLBody(models.NewConnectionPoint("NMI123"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(body), xmlDeclaration) {
		t.Fatalf("body missing declaration: %q", body)
	}
	if strings.Count(string(body), xmlDeclaration) != 1 {
		t.Fatalf("body declaration count wrong: %q", body)
	}
	rawBytes, err := marshalXMLBody([]byte(`<raw/>`))
	if err != nil {
		t.Fatal(err)
	}
	if string(rawBytes) != `<raw/>` {
		t.Fatalf("raw bytes body = %q", rawBytes)
	}
	rawString, err := marshalXMLBody(`<raw-string/>`)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawString) != `<raw-string/>` {
		t.Fatalf("raw string body = %q", rawString)
	}
}

func TestClientPostAndPutXMLReturnNon2xxErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad sep request"))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.PostXML(context.Background(), "/edev", models.NewConnectionPoint("NMI123"), nil)
	if err == nil || !strings.Contains(err.Error(), "status 400: bad sep request") || !strings.Contains(err.Error(), "POST") {
		t.Fatalf("post err = %v", err)
	}
	_, err = client.PutXML(context.Background(), "/edev/1/cp", models.NewConnectionPoint("NMI123"), nil)
	if err == nil || !strings.Contains(err.Error(), "status 400: bad sep request") || !strings.Contains(err.Error(), "PUT") {
		t.Fatalf("put err = %v", err)
	}
}

func TestClientSanitizesHTTPErrorDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"token":"secret-token","pin":12345,"password":false,"client_secret":null,"detail":"bad sep request"}` + "\n" +
			`<password>secret-password</password>` + "\n" +
			`api_key=secret-api-key Authorization: Bearer secret-header` + "\n" +
			`-----BEGIN PRIVATE KEY-----secret-key-----END PRIVATE KEY-----`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = client.GetXML(context.Background(), "/edev?pin=12345&token=secret-token&plain=visible#secret-fragment", &models.EndDeviceList{})
	if err == nil {
		t.Fatal("expected error")
	}
	message := err.Error()
	for _, secret := range []string{"12345", "secret-token", "secret-password", "secret-api-key", "secret-header", "secret-key", "secret-fragment", "false", "null"} {
		if strings.Contains(message, secret) {
			t.Fatalf("error leaked %q: %s", secret, message)
		}
	}
	for _, want := range []string{"pin=%3Credacted%3E", "token=%3Credacted%3E", "plain=%3Credacted%3E", "detail\":\"bad sep request", "<redacted>", "<redacted pem>"} {
		if !strings.Contains(message, want) {
			t.Fatalf("error missing %q: %s", want, message)
		}
	}
}

func TestClientSanitizesDecodeAndRequestErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/bad-xml":
			_, _ = w.Write([]byte(`<EndDeviceList`))
		case "/empty":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = client.GetXML(context.Background(), "/bad-xml?pin=12345&token=secret-token#secret-fragment", &models.EndDeviceList{})
	if err == nil {
		t.Fatal("expected decode error")
	}
	assertErrorDoesNotLeak(t, err, "12345", "secret-token", "secret-fragment")
	if !strings.Contains(err.Error(), "decode ") || !strings.Contains(err.Error(), "pin=%3Credacted%3E") {
		t.Fatalf("decode err = %v", err)
	}
	err = client.GetXML(context.Background(), "/empty?pin=12345", &models.EndDeviceList{})
	if !errors.Is(err, ErrNoContent) {
		t.Fatalf("empty err = %v", err)
	}
	assertErrorDoesNotLeak(t, err, "12345")

	secretURL := "http://example.test/edev?token=secret-token"
	client, err = NewClient(ClientOptions{
		BaseURL: "http://example.test/dcap",
		HTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New(`Get "` + secretURL + `": temporary network error`)
		})},
		Retry: RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = client.GetXML(context.Background(), "/edev?token=secret-token", &models.EndDeviceList{})
	if err == nil {
		t.Fatal("expected request error")
	}
	assertErrorDoesNotLeak(t, err, "secret-token")
	if !strings.Contains(err.Error(), "token=%3Credacted%3E") || !strings.Contains(err.Error(), "temporary network error") {
		t.Fatalf("request err = %v", err)
	}

	client, err = NewClient(ClientOptions{
		BaseURL: "http://example.test/dcap",
		HTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf(`Get "`+secretURL+`": %w`, context.DeadlineExceeded)
		})},
		Retry: RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = client.GetXML(context.Background(), "/edev?token=secret-token", &models.EndDeviceList{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error chain not preserved: %v", err)
	}
	assertErrorDoesNotLeak(t, err, "secret-token")
}

func TestClientRetriesGETServerError(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("try again"))
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:    server.URL + "/dcap",
		HTTPClient: server.Client(),
		Retry:      RetryOptions{MaxRetries: 2, BaseDelay: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out models.EndDeviceList
	if err := client.GetXML(context.Background(), "/edev", &out); err != nil {
		t.Fatal(err)
	}
	if requests != 3 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestClientRetriesPUTAndReplaysBody(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:    server.URL + "/dcap",
		HTTPClient: server.Client(),
		Retry:      RetryOptions{MaxRetries: 1, BaseDelay: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.PutXML(context.Background(), "/edev/1/cp", models.NewConnectionPoint("NMI123"), nil); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 {
		t.Fatalf("bodies length = %d", len(bodies))
	}
	if bodies[0] != bodies[1] || !strings.Contains(bodies[0], `<csipaus:connectionPointId>NMI123</csipaus:connectionPointId>`) {
		t.Fatalf("bodies = %#v", bodies)
	}
}

func TestClientDoesNotRetryPOSTByDefault(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("post failed"))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:    server.URL + "/dcap",
		HTTPClient: server.Client(),
		Retry:      RetryOptions{MaxRetries: 3, BaseDelay: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.PostXML(context.Background(), "/edev", models.NewConnectionPoint("NMI123"), nil)
	if err == nil || !strings.Contains(err.Error(), "post failed") {
		t.Fatalf("err = %v", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestClientRetriesNetworkErrorForIdempotentRequest(t *testing.T) {
	transport := &flakyRoundTripper{}
	httpClient := &http.Client{Transport: transport}
	client, err := NewClient(ClientOptions{
		BaseURL:    "http://example.test/dcap",
		HTTPClient: httpClient,
		Retry:      RetryOptions{MaxRetries: 1, BaseDelay: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out models.EndDeviceList
	if err := client.GetXML(context.Background(), "/edev", &out); err != nil {
		t.Fatal(err)
	}
	if transport.calls != 2 {
		t.Fatalf("calls = %d", transport.calls)
	}
}

func TestClientServerIdentityBypassKeepsChainVerification(t *testing.T) {
	rootCAs, serverCert := testServerIdentityBypassCertificate(t)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{serverCert}}
	server.StartTLS()
	defer server.Close()

	withoutBypass, err := NewClient(ClientOptions{
		BaseURL: server.URL + "/dcap",
		RootCAs: rootCAs,
		Retry:   RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out models.EndDeviceList
	err = withoutBypass.GetXML(context.Background(), "/edev", &out)
	if err == nil {
		t.Fatal("expected hostname verification failure")
	}

	withBypass, err := NewClient(ClientOptions{
		BaseURL:                        server.URL + "/dcap",
		RootCAs:                        rootCAs,
		SkipServerIdentityVerification: true,
		Retry:                          RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := withBypass.GetXML(context.Background(), "/edev", &out); err != nil {
		t.Fatal(err)
	}
}

func TestMarshalXMLBodyReportsInvalidXML(t *testing.T) {
	_, err := marshalXMLBody(func() {})
	if err == nil {
		t.Fatal("expected marshal error")
	}
	if _, ok := err.(*xml.UnsupportedTypeError); !ok {
		t.Fatalf("error = %T %v", err, err)
	}
}

type flakyRoundTripper struct {
	calls int
}

func (f *flakyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls == 1 {
		return nil, errors.New("temporary network error")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{sepXMLMediaType}},
		Body:       io.NopCloser(strings.NewReader(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`)),
		Request:    req,
	}, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func assertErrorDoesNotLeak(t *testing.T, err error, secrets ...string) {
	t.Helper()
	message := err.Error()
	for _, secret := range secrets {
		if strings.Contains(message, secret) {
			t.Fatalf("error leaked %q: %s", secret, message)
		}
	}
}

func testServerIdentityBypassCertificate(t *testing.T) (*x509.CertPool, tls.Certificate) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "wrong.example"},
		DNSNames:     []string{"wrong.example"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTemplate, caCert, &serverKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	serverCert := tls.Certificate{
		Certificate: [][]byte{serverDER},
		PrivateKey:  serverKey,
	}
	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	return roots, serverCert
}

func serverURLForClientTest(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(server.Close)
	return server.URL
}
