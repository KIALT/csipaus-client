package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	csipaus "github.com/longzheng/open-dynamic-export/csipaus-client"
)

func main() {
	if err := runCertTool(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runCertTool(args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return flag.ErrHelp
	}
	switch args[0] {
	case "lfdi":
		return runLFDI(args[1:], stdout)
	case "chain":
		return runChain(args[1:], stdout)
	case "csr":
		return runCSR(args[1:], stdout)
	case "device-cert":
		return runDeviceCert(args[1:], stdout)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runLFDI(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("lfdi", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	certPath := fs.String("cert", "", "certificate PEM path")
	dashes := fs.Bool("dashes", false, "print LFDI with dashes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *certPath == "" {
		return fmt.Errorf("lfdi: -cert is required")
	}
	ids, err := csipaus.ReadCertificateIdentifiers(*certPath)
	if err != nil {
		return err
	}
	lfdi := ids.LFDI
	if *dashes {
		lfdi = csipaus.FormatLFDIWithDashes(lfdi)
	}
	fmt.Fprintf(stdout, "fingerprint=%s\nlfdi=%s\nsfdi=%s\n", ids.Fingerprint, lfdi, ids.SFDI)
	return nil
}

func runChain(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("chain", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	certPath := fs.String("cert", "", "certificate chain PEM path")
	rootCAPath := fs.String("ca", "", "optional root CA PEM path for verification")
	verify := fs.Bool("verify", false, "verify certificate chain signatures, CA usage, and validity")
	atValue := fs.String("at", "", "optional RFC3339 verification time")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *certPath == "" {
		return fmt.Errorf("chain: -cert is required")
	}
	certPEM, err := os.ReadFile(*certPath)
	if err != nil {
		return err
	}
	infos, err := csipaus.InspectCertificateChainPEM(certPEM)
	if err != nil {
		return err
	}
	for _, info := range infos {
		fmt.Fprintf(stdout, "cert[%d]\n", info.Index)
		fmt.Fprintf(stdout, "subject=%s\n", info.Subject)
		fmt.Fprintf(stdout, "issuer=%s\n", info.Issuer)
		fmt.Fprintf(stdout, "serial=%s\n", info.Serial)
		fmt.Fprintf(stdout, "isCA=%t\n", info.IsCA)
		fmt.Fprintf(stdout, "notBefore=%s\n", info.NotBefore.UTC().Format(time.RFC3339))
		fmt.Fprintf(stdout, "notAfter=%s\n", info.NotAfter.UTC().Format(time.RFC3339))
		fmt.Fprintf(stdout, "fingerprint=%s\n", info.Identifiers.Fingerprint)
		fmt.Fprintf(stdout, "lfdi=%s\n", info.Identifiers.LFDI)
		fmt.Fprintf(stdout, "sfdi=%s\n", info.Identifiers.SFDI)
	}
	if !*verify {
		return nil
	}
	var rootCAPEM []byte
	if *rootCAPath != "" {
		rootCAPEM, err = os.ReadFile(*rootCAPath)
		if err != nil {
			return err
		}
	}
	at, err := parseOptionalTime(*atValue)
	if err != nil {
		return err
	}
	path, err := csipaus.VerifyCertificateChainPEM(certPEM, rootCAPEM, at)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "verify=ok\nverifiedCerts=%d\n", len(path))
	return nil
}

func runCSR(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("csr", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	csrOut := fs.String("csr-out", "device.csr", "CSR output path")
	keyOut := fs.String("key-out", "device.key", "private key output path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	csrPEM, keyPEM, err := csipaus.GenerateDeviceCSRAndKeyPEM()
	if err != nil {
		return err
	}
	if err := writeFile0600(*csrOut, csrPEM); err != nil {
		return err
	}
	if err := writeFile0600(*keyOut, keyPEM); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "csr=%s\nkey=%s\n", *csrOut, *keyOut)
	return nil
}

func runDeviceCert(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("device-cert", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	csrPath := fs.String("csr", "", "device CSR PEM path")
	micaCertPath := fs.String("mica-cert", "", "MICA certificate chain PEM path")
	micaKeyPath := fs.String("mica-key", "", "MICA private key PEM path")
	outPath := fs.String("out", "device.crt", "device certificate chain output path")
	pen := fs.String("pen", "", "PEN for critical hardwareModuleName SAN")
	hardwareIDHex := fs.String("hardware-id-hex", "", "optional hardware ID hex for critical hardwareModuleName SAN")
	notBeforeValue := fs.String("not-before", "", "optional RFC3339 notBefore")
	notAfterValue := fs.String("not-after", "", "optional RFC3339 notAfter")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *csrPath == "" || *micaCertPath == "" || *micaKeyPath == "" {
		return fmt.Errorf("device-cert: -csr, -mica-cert, and -mica-key are required")
	}
	if strings.TrimSpace(*pen) == "" {
		return fmt.Errorf("device-cert: -pen is required for hardwareModuleName SAN")
	}
	csrPEM, err := os.ReadFile(*csrPath)
	if err != nil {
		return err
	}
	micaCertPEM, err := os.ReadFile(*micaCertPath)
	if err != nil {
		return err
	}
	micaKeyPEM, err := os.ReadFile(*micaKeyPath)
	if err != nil {
		return err
	}
	hardwareID, err := parseOptionalHex(*hardwareIDHex)
	if err != nil {
		return err
	}
	notBefore, err := parseOptionalTime(*notBeforeValue)
	if err != nil {
		return err
	}
	notAfter, err := parseOptionalTime(*notAfterValue)
	if err != nil {
		return err
	}
	certPEM, ids, err := csipaus.GenerateDeviceCertificatePEM(csipaus.DeviceCertificateOptions{
		CSRPEM:      csrPEM,
		MICACertPEM: micaCertPEM,
		MICAKeyPEM:  micaKeyPEM,
		PEN:         *pen,
		HardwareID:  hardwareID,
		NotBefore:   notBefore,
		NotAfter:    notAfter,
	})
	if err != nil {
		return err
	}
	if err := writeFile0600(*outPath, certPEM); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "cert=%s\nfingerprint=%s\nlfdi=%s\nsfdi=%s\n", *outPath, ids.Fingerprint, ids.LFDI, ids.SFDI)
	return nil
}

func writeFile0600(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func parseOptionalHex(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	out, err := hex.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("parse -hardware-id-hex: %w", err)
	}
	return out, nil
}

func parseOptionalTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	out, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, err
	}
	return out.UTC(), nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  csipaus-cert lfdi -cert device.crt [-dashes]")
	fmt.Fprintln(w, "  csipaus-cert chain -cert device.crt [-verify] [-ca serca.crt] [-at RFC3339]")
	fmt.Fprintln(w, "  csipaus-cert csr -csr-out device.csr -key-out device.key")
	fmt.Fprintln(w, "  csipaus-cert device-cert -csr device.csr -mica-cert mica.crt -mica-key mica.key -out device.crt -pen 12345 [-hardware-id-hex 001122] [-not-before RFC3339] [-not-after RFC3339]")
}
