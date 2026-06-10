package csipaus

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestCertificateIdentifiers(t *testing.T) {
	certPEM, _, der := testCertificatePEM(t)

	ids, err := IdentifiersFromPEM(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	if ids.Fingerprint != fingerprint {
		t.Fatalf("fingerprint = %s, want %s", ids.Fingerprint, fingerprint)
	}
	if ids.LFDI != fingerprint[:40] {
		t.Fatalf("LFDI = %s, want %s", ids.LFDI, fingerprint[:40])
	}
	if len(ids.SFDI) < 10 {
		t.Fatalf("SFDI too short: %s", ids.SFDI)
	}
}

func TestGenerateDeviceCSRAndKeyPEM(t *testing.T) {
	csrPEM, keyPEM, err := GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	csr, err := ParseCertificateRequestPEM(csrPEM)
	if err != nil {
		t.Fatal(err)
	}
	if err := csr.CheckSignature(); err != nil {
		t.Fatal(err)
	}
	if len(csr.Subject.Names) != 0 {
		t.Fatalf("CSR subject = %#v", csr.Subject)
	}
	if _, err := ParseECPrivateKeyPEM(keyPEM); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateDeviceCertificatePEM(t *testing.T) {
	csrPEM, _, err := GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	micaCertPEM, micaKeyPEM, micaCert := testMICACertificatePEM(t)
	sercaCertPEM, _, _ := testCertificatePEM(t)
	micaChainPEM := append(append([]byte{}, micaCertPEM...), sercaCertPEM...)
	certPEM, ids, err := GenerateDeviceCertificatePEM(DeviceCertificateOptions{
		CSRPEM:      csrPEM,
		MICACertPEM: micaChainPEM,
		MICAKeyPEM:  micaKeyPEM,
		PEN:         "12345",
		HardwareID:  []byte("test-hardware-id"),
		NotBefore:   time.Unix(100, 0).UTC(),
		NotAfter:    time.Unix(200, 0).UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	certs, err := ParseCertificatesPEM(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	if len(certs) != 3 {
		t.Fatalf("cert chain length = %d", len(certs))
	}
	device := certs[0]
	if device.Subject.String() != "" {
		t.Fatalf("device subject = %q", device.Subject.String())
	}
	if device.Issuer.String() != micaCert.Subject.String() {
		t.Fatalf("issuer = %q want %q", device.Issuer.String(), micaCert.Subject.String())
	}
	if !device.NotAfter.Equal(time.Unix(200, 0).UTC()) {
		t.Fatalf("NotAfter = %s", device.NotAfter)
	}
	if ids.LFDI != IdentifiersFromDER(device.Raw).LFDI {
		t.Fatalf("LFDI = %s", ids.LFDI)
	}
	if !hasCriticalExtension(device.Extensions, subjectAltNameOID) {
		t.Fatal("device certificate missing critical subjectAltName hardwareModuleName extension")
	}
	if !hasCriticalExtension(device.Extensions, basicConstraintsOID) {
		t.Fatal("device certificate missing critical basicConstraints extension")
	}
	if !hasCriticalExtension(device.Extensions, certificatePoliciesOID) {
		t.Fatal("device certificate missing critical certificatePolicies extension")
	}
	if err := device.CheckSignatureFrom(micaCert); err != nil {
		t.Fatal(err)
	}
}

func TestCertificatePEMHelpers(t *testing.T) {
	first, _, firstDER := testCertificatePEM(t)
	second, _, _ := testCertificatePEM(t)
	chain := append(append([]byte{}, first...), second...)
	got, err := FirstCertificatePEM(chain)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := IdentifiersFromPEM(got)
	if err != nil {
		t.Fatal(err)
	}
	if ids.LFDI != IdentifiersFromDER(firstDER).LFDI {
		t.Fatalf("first cert LFDI = %s", ids.LFDI)
	}
	if formatted := FormatLFDIWithDashes("AAAABBBBCCCC"); formatted != "AAAA-BBBB-CCCC" {
		t.Fatalf("formatted LFDI = %s", formatted)
	}
	if !bytes.Equal(EnsureTrailingNewline([]byte("abc")), []byte("abc\n")) {
		t.Fatal("missing trailing newline")
	}
}

func TestInspectAndVerifyCertificateChainPEM(t *testing.T) {
	csrPEM, _, err := GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	micaCertPEM, micaKeyPEM, micaCert := testMICACertificatePEM(t)
	certPEM, ids, err := GenerateDeviceCertificatePEM(DeviceCertificateOptions{
		CSRPEM:      csrPEM,
		MICACertPEM: micaCertPEM,
		MICAKeyPEM:  micaKeyPEM,
		PEN:         "12345",
		HardwareID:  []byte("test-hardware-id"),
		NotBefore:   time.Unix(100, 0).UTC(),
		NotAfter:    time.Unix(10000, 0).UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	infos, err := InspectCertificateChainPEM(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 2 {
		t.Fatalf("chain infos length = %d", len(infos))
	}
	if infos[0].Identifiers.LFDI != ids.LFDI {
		t.Fatalf("device info LFDI = %s, want %s", infos[0].Identifiers.LFDI, ids.LFDI)
	}
	if infos[0].IsCA {
		t.Fatal("device certificate reported as CA")
	}
	if !infos[1].IsCA || infos[1].Subject != micaCert.Subject.String() {
		t.Fatalf("MICA info = %#v", infos[1])
	}
	path, err := VerifyCertificateChainPEM(certPEM, nil, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 2 {
		t.Fatalf("verified path length = %d", len(path))
	}
	leafPEM, err := FirstCertificatePEM(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	path, err = VerifyCertificateChainPEM(leafPEM, micaCertPEM, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 2 {
		t.Fatalf("verified path with explicit root length = %d", len(path))
	}
	if _, err := VerifyCertificateChainPEM(leafPEM, nil, time.Unix(200, 0).UTC()); err == nil || !strings.Contains(err.Error(), "root CA PEM is required") {
		t.Fatalf("missing root error = %v", err)
	}
	if _, err := VerifyCertificateChainPEM(certPEM, nil, time.Unix(1, 0).UTC()); err == nil || !strings.Contains(err.Error(), "not valid before") {
		t.Fatalf("time error = %v", err)
	}
}

func hasCriticalExtension(extensions []pkix.Extension, oid asn1.ObjectIdentifier) bool {
	for _, extension := range extensions {
		if extension.Id.Equal(oid) && extension.Critical {
			return true
		}
	}
	return false
}

func testCertificatePEM(t *testing.T) ([]byte, []byte, []byte) {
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
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var certPEM bytes.Buffer
	if err := pem.Encode(&certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatal(err)
	}
	var keyPEM bytes.Buffer
	if err := pem.Encode(&keyPEM, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}); err != nil {
		t.Fatal(err)
	}
	return certPEM.Bytes(), keyPEM.Bytes(), der
}

func testMICACertificatePEM(t *testing.T) ([]byte, []byte, *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	subjectKeyID := []byte{1, 2, 3, 4}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(100),
		Subject:               pkix.Name{CommonName: "MICA"},
		NotBefore:             time.Unix(0, 0),
		NotAfter:              IndefiniteCertificateExpiry,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		SubjectKeyId:          subjectKeyID,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var certPEM bytes.Buffer
	if err := pem.Encode(&certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatal(err)
	}
	var keyPEM bytes.Buffer
	if err := pem.Encode(&keyPEM, &pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}); err != nil {
		t.Fatal(err)
	}
	return certPEM.Bytes(), keyPEM.Bytes(), cert
}
