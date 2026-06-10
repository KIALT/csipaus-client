package csipaus

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const sepXMLMediaType = "application/sep+xml"
const xmlDeclaration = `<?xml version="1.0"?>` + "\n"

var ErrNoContent = errors.New("SEP2 response has no XML content")

var (
	pemBlockRE            = regexp.MustCompile(`(?s)-----BEGIN [^-]+-----.*?-----END [^-]+-----`)
	jsonSensitiveFieldRE  = regexp.MustCompile(`(?i)("(?:access[_-]?token|api[_-]?key|authorization|client[_-]?secret|password|pin|private[_-]?key|secret|token)"\s*:\s*")[^"]*(")`)
	jsonSensitiveScalarRE = regexp.MustCompile(`(?i)("(?:access[_-]?token|api[_-]?key|authorization|client[_-]?secret|password|pin|private[_-]?key|secret|token)"\s*:\s*)(?:-?\d+(?:\.\d+)?|true|false|null)`)
	xmlSensitiveFieldRE   = regexp.MustCompile(`(?is)(<\s*(?:access[_-]?token|api[_-]?key|authorization|client[_-]?secret|password|pin|private[_-]?key|secret|token)\b[^>]*>).*?(<\s*/\s*(?:access[_-]?token|api[_-]?key|authorization|client[_-]?secret|password|pin|private[_-]?key|secret|token)\s*>)`)
	formSensitiveFieldRE  = regexp.MustCompile(`(?i)\b((?:access[_-]?token|api[_-]?key|authorization|client[_-]?secret|password|pin|private[_-]?key|secret|token)=)[^&\s]+`)
	headerSensitiveRE     = regexp.MustCompile(`(?i)\b((?:authorization|x-api-key|api-key|token)\s*:\s*)[^\r\n]+`)
)

type Client struct {
	BaseURL    *url.URL
	HTTPClient *http.Client
	LFDI       string
	SFDI       string
	PEN        string
	UserAgent  string
	Retry      RetryOptions
}

type ClientOptions struct {
	BaseURL     string
	Certificate *tls.Certificate
	RootCAs     *x509.CertPool
	HTTPClient  *http.Client
	Identifiers CertificateIdentifiers
	PEN         string
	UserAgent   string
	// SkipServerIdentityVerification keeps certificate chain validation but skips
	// hostname verification. This is only for IEEE 2030.5 servers whose
	// certificate identity does not match the URL host.
	SkipServerIdentityVerification bool
	RequestTimeout                 time.Duration
	Retry                          RetryOptions
}

type PEMClientOptions struct {
	BaseURL    string
	CertPEM    []byte
	KeyPEM     []byte
	RootCAs    *x509.CertPool
	HTTPClient *http.Client
	PEN        string
	UserAgent  string
	// SkipServerIdentityVerification keeps certificate chain validation but skips
	// hostname verification. This is only for IEEE 2030.5 servers whose
	// certificate identity does not match the URL host.
	SkipServerIdentityVerification bool
	RequestTimeout                 time.Duration
	Retry                          RetryOptions
}

type RetryOptions struct {
	Disable    bool
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	RetryPOST  bool
}

func NewClient(opts ClientOptions) (*Client, error) {
	base, err := url.Parse(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	if base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("base URL must be absolute: %q", opts.BaseURL)
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: opts.RootCAs}
		if opts.Certificate != nil {
			tlsConfig.Certificates = []tls.Certificate{*opts.Certificate}
		}
		if opts.SkipServerIdentityVerification {
			configureSkipServerIdentityVerification(tlsConfig, opts.RootCAs)
		}
		httpClient = &http.Client{
			Transport: &http.Transport{TLSClientConfig: tlsConfig},
			Timeout:   opts.RequestTimeout,
		}
	}
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = "open-dynamic-export-csipaus-go"
	}
	return &Client{
		BaseURL:    base,
		HTTPClient: httpClient,
		LFDI:       opts.Identifiers.LFDI,
		SFDI:       opts.Identifiers.SFDI,
		PEN:        NormalizePEN(opts.PEN),
		UserAgent:  userAgent,
		Retry:      normalizeRetryOptions(opts.Retry),
	}, nil
}

func NewClientFromPEM(opts PEMClientOptions) (*Client, error) {
	cert, err := tls.X509KeyPair(opts.CertPEM, opts.KeyPEM)
	if err != nil {
		return nil, err
	}
	if len(cert.Certificate) == 0 {
		return nil, errors.New("certificate chain is empty")
	}
	return NewClient(ClientOptions{
		BaseURL:                        opts.BaseURL,
		Certificate:                    &cert,
		RootCAs:                        opts.RootCAs,
		HTTPClient:                     opts.HTTPClient,
		Identifiers:                    IdentifiersFromDER(cert.Certificate[0]),
		PEN:                            opts.PEN,
		UserAgent:                      opts.UserAgent,
		SkipServerIdentityVerification: opts.SkipServerIdentityVerification,
		RequestTimeout:                 opts.RequestTimeout,
		Retry:                          opts.Retry,
	})
}

func (c *Client) ResolveHref(href string) (string, error) {
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", err
	}
	return c.BaseURL.ResolveReference(ref).String(), nil
}

func (c *Client) GetXML(ctx context.Context, href string, out any) error {
	if ok, err := c.GetOptionalXML(ctx, href, out); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("GET %s: %w", sanitizeErrorURL(href), ErrNoContent)
	}
	return nil
}

func (c *Client) GetOptionalXML(ctx context.Context, href string, out any) (bool, error) {
	resolved, err := c.ResolveHref(href)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolved, nil)
	if err != nil {
		return false, err
	}
	c.setSEPHeaders(req)

	resp, err := c.do(req, nil)
	if err != nil {
		return false, requestError(http.MethodGet, resolved, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return false, httpStatusError(http.MethodGet, resolved, resp.StatusCode, body)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return false, nil
	}
	decoder := xml.NewDecoder(strings.NewReader(string(body)))
	if err := decoder.Decode(out); err != nil {
		return false, fmt.Errorf("decode %s: %w", sanitizeErrorURL(resolved), err)
	}
	return true, nil
}

func (c *Client) PostXML(ctx context.Context, href string, in any, out any) (*http.Response, error) {
	return c.doXML(ctx, http.MethodPost, href, in, out)
}

func (c *Client) PutXML(ctx context.Context, href string, in any, out any) (*http.Response, error) {
	return c.doXML(ctx, http.MethodPut, href, in, out)
}

func (c *Client) doXML(ctx context.Context, method, href string, in any, out any) (*http.Response, error) {
	resolved, err := c.ResolveHref(href)
	if err != nil {
		return nil, err
	}
	body, err := marshalXMLBody(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, resolved, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	c.setSEPHeaders(req)

	resp, err := c.do(req, body)
	if err != nil {
		return nil, requestError(method, resolved, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return resp, httpStatusError(method, resolved, resp.StatusCode, body)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp, nil
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp, err
	}
	if len(strings.TrimSpace(string(responseBody))) == 0 {
		return resp, nil
	}
	decoder := xml.NewDecoder(bytes.NewReader(responseBody))
	if err := decoder.Decode(out); err != nil {
		return resp, fmt.Errorf("decode %s: %w", sanitizeErrorURL(resolved), err)
	}
	return resp, nil
}

func (c *Client) do(req *http.Request, body []byte) (*http.Response, error) {
	retry := c.Retry
	if retry.Disable || !isRetryableMethod(req.Method, retry) {
		return c.HTTPClient.Do(req)
	}
	attempts := retry.MaxRetries + 1
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		attemptReq := req.Clone(req.Context())
		if body != nil {
			attemptReq.Body = io.NopCloser(bytes.NewReader(body))
			attemptReq.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(body)), nil
			}
			attemptReq.ContentLength = int64(len(body))
		}
		resp, err := c.HTTPClient.Do(attemptReq)
		if err == nil && !shouldRetryStatus(resp.StatusCode) {
			return resp, nil
		}
		if attempt == attempts-1 {
			if err != nil {
				return nil, err
			}
			return resp, nil
		}
		if err != nil {
			lastErr = err
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		if delay := retryDelay(retry, attempt); delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-req.Context().Done():
				timer.Stop()
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, req.Context().Err()
			case <-timer.C:
			}
		}
	}
	return nil, lastErr
}

func (c *Client) setSEPHeaders(req *http.Request) {
	req.Header.Set("Accept", sepXMLMediaType)
	req.Header.Set("Content-Type", sepXMLMediaType)
	req.Header.Set("User-Agent", c.UserAgent)
}

func marshalXMLBody(in any) ([]byte, error) {
	switch v := in.(type) {
	case nil:
		return nil, nil
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		body, err := xml.Marshal(in)
		if err != nil {
			return nil, err
		}
		return append([]byte(xmlDeclaration), body...), nil
	}
}

func httpStatusError(method string, resolved string, status int, body []byte) error {
	message := strings.TrimSpace(sanitizeErrorBody(string(body)))
	if message == "" {
		return fmt.Errorf("%s %s failed: status %d", method, sanitizeErrorURL(resolved), status)
	}
	return fmt.Errorf("%s %s failed: status %d: %s", method, sanitizeErrorURL(resolved), status, message)
}

func requestError(method string, resolved string, err error) error {
	if err == nil {
		return nil
	}
	message := sanitizeErrorBody(strings.ReplaceAll(err.Error(), resolved, sanitizeErrorURL(resolved)))
	return &sanitizedRequestError{
		method:  method,
		url:     sanitizeErrorURL(resolved),
		message: message,
		err:     err,
	}
}

type sanitizedRequestError struct {
	method  string
	url     string
	message string
	err     error
}

func (e *sanitizedRequestError) Error() string {
	return fmt.Sprintf("%s %s failed: %s", e.method, e.url, e.message)
}

func (e *sanitizedRequestError) Unwrap() error {
	return e.err
}

func sanitizeErrorURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	query := parsed.Query()
	if len(query) > 0 {
		for key, values := range query {
			redacted := make([]string, len(values))
			for i := range redacted {
				redacted[i] = "<redacted>"
			}
			query[key] = redacted
		}
		parsed.RawQuery = query.Encode()
	}
	if parsed.Fragment != "" {
		parsed.Fragment = "<redacted>"
	}
	return parsed.String()
}

func sanitizeErrorBody(body string) string {
	body = pemBlockRE.ReplaceAllString(body, "<redacted pem>")
	body = jsonSensitiveFieldRE.ReplaceAllString(body, "$1<redacted>$2")
	body = jsonSensitiveScalarRE.ReplaceAllString(body, `$1"<redacted>"`)
	body = xmlSensitiveFieldRE.ReplaceAllString(body, "$1<redacted>$2")
	body = formSensitiveFieldRE.ReplaceAllString(body, "$1<redacted>")
	body = headerSensitiveRE.ReplaceAllString(body, "$1<redacted>")
	return body
}

func normalizeRetryOptions(options RetryOptions) RetryOptions {
	if options.Disable {
		return options
	}
	if !retryOptionsConfigured(options) {
		options.MaxRetries = 5
		options.BaseDelay = 100 * time.Millisecond
		options.MaxDelay = 5 * time.Second
		return options
	}
	if options.MaxRetries == 0 {
		options.MaxRetries = 5
	}
	if options.MaxDelay == 0 {
		options.MaxDelay = 5 * time.Second
	}
	return options
}

func retryOptionsConfigured(options RetryOptions) bool {
	return options.Disable ||
		options.MaxRetries != 0 ||
		options.BaseDelay != 0 ||
		options.MaxDelay != 0 ||
		options.RetryPOST
}

func isRetryableMethod(method string, retry RetryOptions) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	case http.MethodPost:
		return retry.RetryPOST
	default:
		return false
	}
}

func shouldRetryStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

func retryDelay(retry RetryOptions, attempt int) time.Duration {
	if retry.BaseDelay <= 0 {
		return 0
	}
	delay := retry.BaseDelay
	for i := 0; i < attempt; i++ {
		delay *= 2
		if delay >= retry.MaxDelay {
			return retry.MaxDelay
		}
	}
	if delay > retry.MaxDelay {
		return retry.MaxDelay
	}
	return delay
}

func configureSkipServerIdentityVerification(tlsConfig *tls.Config, roots *x509.CertPool) {
	tlsConfig.InsecureSkipVerify = true
	tlsConfig.VerifyPeerCertificate = func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return errors.New("server certificate chain is empty")
		}
		certs := make([]*x509.Certificate, 0, len(rawCerts))
		for _, raw := range rawCerts {
			cert, err := x509.ParseCertificate(raw)
			if err != nil {
				return err
			}
			certs = append(certs, cert)
		}
		intermediates := x509.NewCertPool()
		for _, cert := range certs[1:] {
			intermediates.AddCert(cert)
		}
		verifyRoots := roots
		if verifyRoots == nil {
			systemRoots, err := x509.SystemCertPool()
			if err != nil {
				return err
			}
			verifyRoots = systemRoots
		}
		_, err := certs[0].Verify(x509.VerifyOptions{
			Roots:         verifyRoots,
			Intermediates: intermediates,
			CurrentTime:   time.Now(),
		})
		return err
	}
}
