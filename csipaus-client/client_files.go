package csipaus

import (
	"crypto/x509"
	"errors"
	"os"
	"time"
)

type FileClientOptions struct {
	BaseURL                        string
	CertPath                       string
	KeyPath                        string
	RootCAPath                     string
	RootCAPEM                      []byte
	RootCAs                        *x509.CertPool
	PEN                            string
	UserAgent                      string
	SkipServerIdentityVerification bool
	RequestTimeout                 time.Duration
	Retry                          RetryOptions
}

func NewClientFromFiles(opts FileClientOptions) (*Client, error) {
	if opts.CertPath == "" || opts.KeyPath == "" {
		return nil, errors.New("certificate and key paths are required")
	}
	cert, ids, err := LoadClientCertificate(opts.CertPath, opts.KeyPath)
	if err != nil {
		return nil, err
	}
	roots := opts.RootCAs
	if roots == nil && len(opts.RootCAPEM) > 0 {
		roots, err = LoadCertPoolPEM(opts.RootCAPEM)
		if err != nil {
			return nil, err
		}
	}
	if roots == nil && opts.RootCAPath != "" {
		roots, err = LoadCertPoolFile(opts.RootCAPath)
		if err != nil {
			return nil, err
		}
	}
	return NewClient(ClientOptions{
		BaseURL:                        opts.BaseURL,
		Certificate:                    &cert,
		RootCAs:                        roots,
		Identifiers:                    ids,
		PEN:                            opts.PEN,
		UserAgent:                      opts.UserAgent,
		SkipServerIdentityVerification: opts.SkipServerIdentityVerification,
		RequestTimeout:                 opts.RequestTimeout,
		Retry:                          opts.Retry,
	})
}

func LoadCertPoolFile(path string) (*x509.CertPool, error) {
	if path == "" {
		return nil, errors.New("root CA path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadCertPoolPEM(data)
}

func LoadCertPoolPEM(data []byte) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, errors.New("no certificates found in root CA PEM")
	}
	return pool, nil
}
