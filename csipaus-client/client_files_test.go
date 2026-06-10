package csipaus

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestNewClientFromFilesUsesDeviceCertificateAndRootCA(t *testing.T) {
	files := writeMTLSClientFiles(t)
	serverPeerSubjects := []string{}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
			t.Fatalf("peer certificates = %#v", r.TLS)
		}
		serverPeerSubjects = append(serverPeerSubjects, r.TLS.PeerCertificates[0].Subject.CommonName)
		if r.Header.Get("User-Agent") != "csipaus-test" {
			t.Fatalf("User-Agent = %s", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
	}))
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{files.serverCert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    files.rootPool,
		MinVersion:   tls.VersionTLS12,
	}
	server.StartTLS()
	defer server.Close()

	client, err := NewClientFromFiles(FileClientOptions{
		BaseURL:    server.URL + "/dcap",
		CertPath:   files.clientCertPath,
		KeyPath:    files.clientKeyPath,
		RootCAPath: files.rootCAPath,
		UserAgent:  "csipaus-test",
		Retry:      RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if client.LFDI != files.clientIdentifiers.LFDI || client.SFDI != files.clientIdentifiers.SFDI {
		t.Fatalf("client ids = %#v want %#v", CertificateIdentifiers{LFDI: client.LFDI, SFDI: client.SFDI}, files.clientIdentifiers)
	}
	var out models.EndDeviceList
	if err := client.GetXML(context.Background(), "/edev", &out); err != nil {
		t.Fatal(err)
	}
	if len(serverPeerSubjects) != 1 || serverPeerSubjects[0] != "device" {
		t.Fatalf("peer subjects = %#v", serverPeerSubjects)
	}
}

func TestNewClientFromFilesRejectsInvalidRootCA(t *testing.T) {
	dir := t.TempDir()
	certPEM, keyPEM, _ := testCertificatePEM(t)
	certPath := filepath.Join(dir, "device.crt")
	keyPath := filepath.Join(dir, "device.key")
	rootPath := filepath.Join(dir, "root.crt")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rootPath, []byte("not a cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewClientFromFiles(FileClientOptions{
		BaseURL:    serverURLForClientTest(t),
		CertPath:   certPath,
		KeyPath:    keyPath,
		RootCAPath: rootPath,
	})
	if err == nil {
		t.Fatal("expected invalid root CA error")
	}
}

func TestNewApplicationRunnerFromFilesBuildsClientAndRunsStep(t *testing.T) {
	files := writeMTLSClientFiles(t)
	exportLimit := 1200.0
	runner, err := NewApplicationRunnerFromFiles(ApplicationRunnerFileOptions{
		ClientOptions: FileClientOptions{
			BaseURL:   serverURLForClientTest(t),
			CertPath:  files.clientCertPath,
			KeyPath:   files.clientKeyPath,
			RootCAPEM: files.rootCAPEM,
			Retry:     RetryOptions{Disable: true},
			UserAgent: "runner-test",
		},
		RunnerOptions: ApplicationRunnerOptions{
			StepOptions: ApplicationStepOptions{
				ControlOptions: ControlProcessingOptions{
					FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
				},
			},
			Now: func() time.Time { return time.Unix(1000, 0).UTC() },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.client == nil || runner.client.LFDI != files.clientIdentifiers.LFDI {
		t.Fatalf("runner client = %#v", runner.client)
	}
	result := runner.RunOnce(context.Background())
	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if result.Step.Control == nil || result.Step.Control.ActiveLimitSnapshot.OpModExpLimW == nil || result.Step.Control.ActiveLimitSnapshot.OpModExpLimW.Value != 1200 {
		t.Fatalf("step result = %#v", result.Step.Control)
	}
}

type mtlsClientFiles struct {
	rootCAPEM         []byte
	rootCAPath        string
	rootPool          *x509.CertPool
	serverCert        tls.Certificate
	clientCertPath    string
	clientKeyPath     string
	clientIdentifiers CertificateIdentifiers
}

func writeMTLSClientFiles(t *testing.T) mtlsClientFiles {
	t.Helper()
	dir := t.TempDir()
	caPEM, caCert, caKey := testRootCAPEM(t)
	serverCert := testSignedCertificate(t, "server", caCert, caKey, true)
	clientCertPEM, clientKeyPEM, clientDER := testSignedCertificatePEM(t, "device", caCert, caKey, false)
	rootPath := filepath.Join(dir, "root.crt")
	clientCertPath := filepath.Join(dir, "device.crt")
	clientKeyPath := filepath.Join(dir, "device.key")
	if err := os.WriteFile(rootPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientCertPath, clientCertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientKeyPath, clientKeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	rootPool, err := LoadCertPoolPEM(caPEM)
	if err != nil {
		t.Fatal(err)
	}
	return mtlsClientFiles{
		rootCAPEM:         caPEM,
		rootCAPath:        rootPath,
		rootPool:          rootPool,
		serverCert:        serverCert,
		clientCertPath:    clientCertPath,
		clientKeyPath:     clientKeyPath,
		clientIdentifiers: IdentifiersFromDER(clientDER),
	}
}

func testRootCAPEM(t *testing.T) ([]byte, *x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1000),
		Subject:               pkix.Name{CommonName: "test root"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), cert, key
}

func testSignedCertificate(t *testing.T, commonName string, caCert *x509.Certificate, caKey *ecdsa.PrivateKey, server bool) tls.Certificate {
	t.Helper()
	certPEM, keyPEM, _ := testSignedCertificatePEM(t, commonName, caCert, caKey, server)
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func testSignedCertificatePEM(t *testing.T, commonName string, caCert *x509.Certificate, caKey *ecdsa.PrivateKey, server bool) ([]byte, []byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	if server {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		template.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	} else {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		der
}
