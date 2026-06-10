package csipaus

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"
)

var IndefiniteCertificateExpiry = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

var (
	sep2DevGeneric         = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 40732, 1, 1}
	sep2TestCert           = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 40732, 2, 1}
	sep2SelfSigned         = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 40732, 2, 2}
	sep2BulkCert           = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 40732, 2, 4}
	basicConstraintsOID    = asn1.ObjectIdentifier{2, 5, 29, 19}
	certificatePoliciesOID = asn1.ObjectIdentifier{2, 5, 29, 32}
	subjectAltNameOID      = asn1.ObjectIdentifier{2, 5, 29, 17}
	hardwareModuleNameOID  = asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 8, 4}
	defaultDevicePolicies  = []asn1.ObjectIdentifier{sep2DevGeneric, sep2TestCert, sep2SelfSigned, sep2BulkCert}
)

type CertificateIdentifiers struct {
	Fingerprint string
	LFDI        string
	SFDI        string
}

type CertificateChainInfo struct {
	Index       int
	Subject     string
	Issuer      string
	Serial      string
	IsCA        bool
	NotBefore   time.Time
	NotAfter    time.Time
	Identifiers CertificateIdentifiers
}

func LoadClientCertificate(certPath, keyPath string) (tls.Certificate, CertificateIdentifiers, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, CertificateIdentifiers{}, err
	}
	if len(cert.Certificate) == 0 {
		return tls.Certificate{}, CertificateIdentifiers{}, errors.New("certificate chain is empty")
	}
	ids := IdentifiersFromDER(cert.Certificate[0])
	return cert, ids, nil
}

func IdentifiersFromPEM(certPEM []byte) (CertificateIdentifiers, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return CertificateIdentifiers{}, errors.New("no CERTIFICATE PEM block found")
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return CertificateIdentifiers{}, err
	}
	return IdentifiersFromDER(block.Bytes), nil
}

func IdentifiersFromDER(certDER []byte) CertificateIdentifiers {
	sum := sha256.Sum256(certDER)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	return CertificateIdentifiers{
		Fingerprint: fingerprint,
		LFDI:        fingerprint[:40],
		SFDI:        sfdiFromFingerprint(fingerprint),
	}
}

func sfdiFromFingerprint(fingerprint string) string {
	n := new(big.Int)
	n.SetString(fingerprint[:9], 16)
	digits := n.String()
	sum := 0
	for _, r := range digits {
		sum += int(r - '0')
	}
	checksum := (10 - (sum % 10)) % 10
	return fmt.Sprintf("%s%d", digits, checksum)
}

func ReadCertificateIdentifiers(certPath string) (CertificateIdentifiers, error) {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return CertificateIdentifiers{}, err
	}
	return IdentifiersFromPEM(data)
}

func GenerateDeviceCSRAndKeyPEM() ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	csrPEM, err := GenerateDeviceCSRPEM(key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return csrPEM, keyPEM, nil
}

func GenerateDeviceCSRPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	if key == nil {
		return nil, errors.New("private key is required")
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:            pkix.Name{},
		SignatureAlgorithm: x509.ECDSAWithSHA256,
	}, key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER}), nil
}

type DeviceCertificateOptions struct {
	CSRPEM      []byte
	MICACertPEM []byte
	MICAKeyPEM  []byte
	PEN         string
	HardwareID  []byte
	NotBefore   time.Time
	NotAfter    time.Time
	Policies    []asn1.ObjectIdentifier
}

func GenerateDeviceCertificatePEM(opts DeviceCertificateOptions) ([]byte, CertificateIdentifiers, error) {
	csr, err := ParseCertificateRequestPEM(opts.CSRPEM)
	if err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	micaCerts, err := ParseCertificatesPEM(opts.MICACertPEM)
	if err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	if len(micaCerts) == 0 {
		return nil, CertificateIdentifiers{}, errors.New("MICA certificate PEM contains no certificates")
	}
	micaKey, err := ParseECPrivateKeyPEM(opts.MICAKeyPEM)
	if err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	serial, err := randomSerialNumber()
	if err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	notBefore := opts.NotBefore
	if notBefore.IsZero() {
		notBefore = time.Now().UTC()
	}
	notAfter := opts.NotAfter
	if notAfter.IsZero() {
		notAfter = IndefiniteCertificateExpiry
	}
	policies := opts.Policies
	if len(policies) == 0 {
		policies = defaultDevicePolicies
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyAgreement,
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
		AuthorityKeyId:        micaCerts[0].SubjectKeyId,
		ExtraExtensions: []pkix.Extension{
			basicConstraintsExtension(),
			certificatePoliciesExtension(policies),
		},
	}
	if strings.TrimSpace(opts.PEN) != "" {
		extension, err := hardwareModuleNameSubjectAltName(opts.PEN, opts.HardwareID)
		if err != nil {
			return nil, CertificateIdentifiers{}, err
		}
		template.ExtraExtensions = append(template.ExtraExtensions, extension)
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, micaCerts[0], csr.PublicKey, micaKey)
	if err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	var out bytes.Buffer
	if err := pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: certDER}); err != nil {
		return nil, CertificateIdentifiers{}, err
	}
	out.Write(EnsureTrailingNewline(opts.MICACertPEM))
	return out.Bytes(), IdentifiersFromDER(certDER), nil
}

func ParseCertificateRequestPEM(csrPEM []byte) (*x509.CertificateRequest, error) {
	block, _ := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return nil, errors.New("no CERTIFICATE REQUEST PEM block found")
	}
	return x509.ParseCertificateRequest(block.Bytes)
}

func ParseCertificatesPEM(certPEM []byte) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	rest := certPEM
	for {
		block, remaining := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = remaining
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, err
		}
		certs = append(certs, cert)
	}
	return certs, nil
}

func InspectCertificateChainPEM(certPEM []byte) ([]CertificateChainInfo, error) {
	certs, err := ParseCertificatesPEM(certPEM)
	if err != nil {
		return nil, err
	}
	if len(certs) == 0 {
		return nil, errors.New("certificate chain contains no certificates")
	}
	out := make([]CertificateChainInfo, 0, len(certs))
	for index, cert := range certs {
		out = append(out, CertificateChainInfo{
			Index:       index,
			Subject:     cert.Subject.String(),
			Issuer:      cert.Issuer.String(),
			Serial:      strings.ToUpper(cert.SerialNumber.Text(16)),
			IsCA:        cert.IsCA,
			NotBefore:   cert.NotBefore,
			NotAfter:    cert.NotAfter,
			Identifiers: IdentifiersFromDER(cert.Raw),
		})
	}
	return out, nil
}

func VerifyCertificateChainPEM(certPEM []byte, rootCAPEM []byte, at time.Time) ([]*x509.Certificate, error) {
	certs, err := ParseCertificatesPEM(certPEM)
	if err != nil {
		return nil, err
	}
	if len(certs) == 0 {
		return nil, errors.New("certificate chain contains no certificates")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	for index, cert := range certs {
		if err := verifyCertificateTime(cert, at); err != nil {
			return nil, fmt.Errorf("certificate %d: %w", index, err)
		}
	}
	for index := 0; index < len(certs)-1; index++ {
		if err := verifyIssuedBy(certs[index], certs[index+1]); err != nil {
			return nil, fmt.Errorf("certificate %d: %w", index, err)
		}
	}
	path := append([]*x509.Certificate(nil), certs...)
	terminal := certs[len(certs)-1]
	if len(rootCAPEM) > 0 {
		roots, err := ParseCertificatesPEM(rootCAPEM)
		if err != nil {
			return nil, err
		}
		if len(roots) == 0 {
			return nil, errors.New("root CA PEM contains no certificates")
		}
		root, err := findIssuerCertificate(terminal, roots)
		if err != nil {
			return nil, err
		}
		if err := verifyCertificateTime(root, at); err != nil {
			return nil, fmt.Errorf("root CA: %w", err)
		}
		if err := verifyIssuedBy(terminal, root); err != nil {
			return nil, fmt.Errorf("certificate %d: %w", len(certs)-1, err)
		}
		if !bytes.Equal(terminal.Raw, root.Raw) {
			path = append(path, root)
		}
		return path, nil
	}
	if err := verifyRootCertificate(terminal); err != nil {
		return nil, fmt.Errorf("certificate %d: %w", len(certs)-1, err)
	}
	return path, nil
}

func FirstCertificatePEM(certPEM []byte) ([]byte, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("no CERTIFICATE PEM block found")
	}
	return pem.EncodeToMemory(block), nil
}

func ParseECPrivateKeyPEM(keyPEM []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, errors.New("no private key PEM block found")
	}
	switch block.Type {
	case "EC PRIVATE KEY":
		return x509.ParseECPrivateKey(block.Bytes)
	case "PRIVATE KEY":
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		ecKey, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not ECDSA")
		}
		return ecKey, nil
	default:
		return nil, fmt.Errorf("unsupported private key PEM block %q", block.Type)
	}
}

func FormatLFDIWithDashes(lfdi string) string {
	var builder strings.Builder
	for i, r := range lfdi {
		if i > 0 && i%4 == 0 {
			builder.WriteByte('-')
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func EnsureTrailingNewline(value []byte) []byte {
	if len(value) == 0 || value[len(value)-1] == '\n' {
		return value
	}
	out := append([]byte{}, value...)
	return append(out, '\n')
}

func verifyCertificateTime(cert *x509.Certificate, at time.Time) error {
	if at.Before(cert.NotBefore) {
		return fmt.Errorf("not valid before %s", cert.NotBefore.UTC().Format(time.RFC3339))
	}
	if at.After(cert.NotAfter) {
		return fmt.Errorf("expired at %s", cert.NotAfter.UTC().Format(time.RFC3339))
	}
	return nil
}

func verifyIssuedBy(cert *x509.Certificate, issuer *x509.Certificate) error {
	if !bytes.Equal(cert.RawIssuer, issuer.RawSubject) {
		return fmt.Errorf("issuer %q does not match candidate issuer subject %q", cert.Issuer.String(), issuer.Subject.String())
	}
	if err := verifyIssuerCanSign(issuer); err != nil {
		return err
	}
	if err := cert.CheckSignatureFrom(issuer); err != nil {
		return err
	}
	return nil
}

func verifyIssuerCanSign(issuer *x509.Certificate) error {
	if !issuer.IsCA {
		return fmt.Errorf("issuer %q is not a CA certificate", issuer.Subject.String())
	}
	if issuer.KeyUsage != 0 && issuer.KeyUsage&x509.KeyUsageCertSign == 0 {
		return fmt.Errorf("issuer %q cannot sign certificates", issuer.Subject.String())
	}
	return nil
}

func verifyRootCertificate(cert *x509.Certificate) error {
	if !bytes.Equal(cert.RawIssuer, cert.RawSubject) {
		return errors.New("root CA PEM is required when the chain does not end in a self-signed root")
	}
	return verifyIssuedBy(cert, cert)
}

func findIssuerCertificate(cert *x509.Certificate, candidates []*x509.Certificate) (*x509.Certificate, error) {
	for _, candidate := range candidates {
		if !bytes.Equal(cert.RawIssuer, candidate.RawSubject) {
			continue
		}
		if err := cert.CheckSignatureFrom(candidate); err == nil {
			return candidate, nil
		}
	}
	return nil, fmt.Errorf("no root CA signs certificate issued by %q", cert.Issuer.String())
}

func randomSerialNumber() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 159)
	return rand.Int(rand.Reader, limit)
}

func hardwareModuleNameSubjectAltName(pen string, hardwareID []byte) (pkix.Extension, error) {
	hardwareTypeOID, err := parseOID(fmt.Sprintf("1.3.6.1.4.1.40732.%s.1", strings.TrimSpace(pen)))
	if err != nil {
		return pkix.Extension{}, err
	}
	if len(hardwareID) == 0 {
		hardwareID = make([]byte, 16)
		if _, err := rand.Read(hardwareID); err != nil {
			return pkix.Extension{}, err
		}
	}
	hardwareModuleName, err := asn1.Marshal(struct {
		HardwareType asn1.ObjectIdentifier
		HardwareID   []byte
	}{HardwareType: hardwareTypeOID, HardwareID: hardwareID})
	if err != nil {
		return pkix.Extension{}, err
	}
	anotherName, err := asn1.Marshal(struct {
		TypeID asn1.ObjectIdentifier
		Value  asn1.RawValue `asn1:"tag:0,explicit"`
	}{
		TypeID: hardwareModuleNameOID,
		Value:  asn1.RawValue{FullBytes: hardwareModuleName},
	})
	if err != nil {
		return pkix.Extension{}, err
	}
	generalNames, err := asn1.Marshal([]asn1.RawValue{{
		Class:      asn1.ClassContextSpecific,
		Tag:        0,
		IsCompound: true,
		Bytes:      anotherName,
	}})
	if err != nil {
		return pkix.Extension{}, err
	}
	return pkix.Extension{Id: subjectAltNameOID, Critical: true, Value: generalNames}, nil
}

func basicConstraintsExtension() pkix.Extension {
	return pkix.Extension{
		Id:       basicConstraintsOID,
		Critical: true,
		Value:    []byte{0x30, 0x00},
	}
}

func certificatePoliciesExtension(policies []asn1.ObjectIdentifier) pkix.Extension {
	type policyInformation struct {
		Policy asn1.ObjectIdentifier
	}
	values := make([]policyInformation, 0, len(policies))
	for _, policy := range policies {
		values = append(values, policyInformation{Policy: policy})
	}
	value, _ := asn1.Marshal(values)
	return pkix.Extension{Id: certificatePoliciesOID, Critical: true, Value: value}
}

func parseOID(value string) (asn1.ObjectIdentifier, error) {
	parts := strings.Split(value, ".")
	out := make(asn1.ObjectIdentifier, 0, len(parts))
	for _, part := range parts {
		n := new(big.Int)
		if _, ok := n.SetString(part, 10); !ok || !n.IsInt64() {
			return nil, fmt.Errorf("invalid OID %q", value)
		}
		out = append(out, int(n.Int64()))
	}
	return out, nil
}
