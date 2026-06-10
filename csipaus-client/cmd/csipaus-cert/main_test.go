package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	csipaus "github.com/longzheng/open-dynamic-export/csipaus-client"
)

func TestCertToolCSRAndLFDI(t *testing.T) {
	dir := t.TempDir()
	csrPath := filepath.Join(dir, "device.csr")
	keyPath := filepath.Join(dir, "device.key")
	if err := os.WriteFile(csrPath, []byte("old csr"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte("old key"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := runCertTool([]string{"csr", "-csr-out", csrPath, "-key-out", keyPath}, &stdout, ioDiscard{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "csr="+csrPath) || !strings.Contains(stdout.String(), "key="+keyPath) {
		t.Fatalf("stdout = %s", stdout.String())
	}
	csrPEM, err := os.ReadFile(csrPath)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := csipaus.ParseCertificateRequestPEM(csrPEM)
	if err != nil {
		t.Fatal(err)
	}
	if err := csr.CheckSignature(); err != nil {
		t.Fatal(err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := csipaus.ParseECPrivateKeyPEM(keyPEM); err != nil {
		t.Fatal(err)
	}
	assertFileMode(t, csrPath, 0o600)
	assertFileMode(t, keyPath, 0o600)

	certPEM := testCertificatePEM(t)
	certPath := filepath.Join(dir, "device.crt")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if err := runCertTool([]string{"lfdi", "-cert", certPath, "-dashes"}, &stdout, ioDiscard{}); err != nil {
		t.Fatal(err)
	}
	ids, err := csipaus.ReadCertificateIdentifiers(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "lfdi="+csipaus.FormatLFDIWithDashes(ids.LFDI)) || !strings.Contains(stdout.String(), "sfdi="+ids.SFDI) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestCertToolDeviceCert(t *testing.T) {
	dir := t.TempDir()
	csrPEM, _, err := csipaus.GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	csrPath := filepath.Join(dir, "device.csr")
	if err := os.WriteFile(csrPath, csrPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	micaCertPEM, micaKeyPEM := testMICAPEM(t)
	micaCertPath := filepath.Join(dir, "mica.crt")
	micaKeyPath := filepath.Join(dir, "mica.key")
	if err := os.WriteFile(micaCertPath, micaCertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(micaKeyPath, micaKeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "device.crt")
	if err := os.WriteFile(outPath, []byte("old cert"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := runCertTool([]string{
		"device-cert",
		"-csr", csrPath,
		"-mica-cert", micaCertPath,
		"-mica-key", micaKeyPath,
		"-out", outPath,
		"-pen", "12345",
		"-hardware-id-hex", "00112233445566778899aabbccddeeff",
		"-not-before", "2024-01-01T00:00:00Z",
		"-not-after", "2025-01-01T00:00:00Z",
	}, &stdout, ioDiscard{}); err != nil {
		t.Fatal(err)
	}
	certPEM, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	certs, err := csipaus.ParseCertificatesPEM(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	if len(certs) != 2 {
		t.Fatalf("cert chain length = %d", len(certs))
	}
	assertFileMode(t, outPath, 0o600)
	ids := csipaus.IdentifiersFromDER(certs[0].Raw)
	if !strings.Contains(stdout.String(), "lfdi="+ids.LFDI) || !strings.Contains(stdout.String(), "sfdi="+ids.SFDI) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestCertToolChainInspectAndVerify(t *testing.T) {
	dir := t.TempDir()
	csrPEM, _, err := csipaus.GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	micaCertPEM, micaKeyPEM := testMICAPEM(t)
	certPEM, ids, err := csipaus.GenerateDeviceCertificatePEM(csipaus.DeviceCertificateOptions{
		CSRPEM:      csrPEM,
		MICACertPEM: micaCertPEM,
		MICAKeyPEM:  micaKeyPEM,
		PEN:         "12345",
		NotBefore:   time.Unix(100, 0).UTC(),
		NotAfter:    time.Unix(10000, 0).UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "device.crt")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := runCertTool([]string{"chain", "-cert", certPath, "-verify", "-at", "1970-01-01T00:03:20Z"}, &stdout, ioDiscard{}); err != nil {
		t.Fatal(err)
	}
	out := stdout.String()
	for _, want := range []string{"cert[0]", "cert[1]", "subject=", "issuer=", "isCA=true", "lfdi=" + ids.LFDI, "verify=ok", "verifiedCerts=2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestCertToolDeviceCertRequiresPEN(t *testing.T) {
	dir := t.TempDir()
	csrPEM, _, err := csipaus.GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	csrPath := filepath.Join(dir, "device.csr")
	if err := os.WriteFile(csrPath, csrPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	micaCertPEM, micaKeyPEM := testMICAPEM(t)
	micaCertPath := filepath.Join(dir, "mica.crt")
	micaKeyPath := filepath.Join(dir, "mica.key")
	if err := os.WriteFile(micaCertPath, micaCertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(micaKeyPath, micaKeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	err = runCertTool([]string{
		"device-cert",
		"-csr", csrPath,
		"-mica-cert", micaCertPath,
		"-mica-key", micaKeyPath,
		"-out", filepath.Join(dir, "device.crt"),
	}, ioDiscard{}, ioDiscard{})
	if err == nil || !strings.Contains(err.Error(), "-pen is required") {
		t.Fatalf("err = %v", err)
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}

func assertFileMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %#o, want %#o", path, got, want)
	}
}

func testCertificatePEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Unix(0, 0),
		NotAfter:     time.Unix(3600, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func testMICAPEM(t *testing.T) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(100),
		Subject:               pkix.Name{CommonName: "MICA"},
		NotBefore:             time.Unix(0, 0),
		NotAfter:              csipaus.IndefiniteCertificateExpiry,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		SubjectKeyId:          []byte{1, 2, 3, 4},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}
