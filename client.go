package igaming

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the production API origin.
	DefaultBaseURL = "https://api.2wpower.com"
	// DefaultTimeout includes reading the entire response.
	DefaultTimeout = 10 * time.Second
	// ComplianceReportMediaType is the media type used by the compliance endpoint.
	ComplianceReportMediaType = "application/vnd.2wpower.compliance-report+json"

	jsonType      = "application/json"
	responseLimit = 2 << 20
	errorLimit    = 16 << 10
)

// Config configures a Client. Its zero value selects production defaults.
type Config struct {
	// BaseURL is a trusted origin override. HTTP requires a literal loopback IP.
	BaseURL string
	// Timeout bounds the HTTP exchange. Zero selects DefaultTimeout.
	Timeout time.Duration
}

// Client accesses the 2WinPower API and is safe for concurrent use.
// Construct a Client with NewClient. An uninitialized client or nil context
// causes request methods to return a [ValidationError].
type Client struct {
	base      url.URL
	timeout   time.Duration
	transport *http.Transport
}

// NewClient validates config and builds an isolated HTTP client.
func NewClient(config Config) (*Client, error) {
	if config.BaseURL == "" {
		config.BaseURL = DefaultBaseURL
	}
	base, err := url.Parse(config.BaseURL)
	if err != nil || !validOrigin(base, config.BaseURL) {
		return nil, &ValidationError{"base URL", "must be an HTTPS origin or a loopback HTTP origin"}
	}
	if config.Timeout < 0 {
		return nil, &ValidationError{"timeout", "must be non-negative"}
	}
	if config.Timeout == 0 {
		config.Timeout = DefaultTimeout
	}
	protocols := new(http.Protocols)
	// HTTP/2 has an independent retry mechanism. Use HTTP/1.1 with keep-alive.
	protocols.SetHTTP1(true)
	transport := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: DefaultTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    DefaultTimeout,
		MaxIdleConns:           32,
		MaxIdleConnsPerHost:    16,
		IdleConnTimeout:        90 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		Protocols:              protocols,
	}
	return &Client{base: *base, timeout: config.Timeout, transport: transport}, nil
}

func validOrigin(u *url.URL, raw string) bool {
	if u.Opaque != "" || u.User != nil || u.Hostname() == "" || strings.ContainsAny(raw, "?#") ||
		(u.EscapedPath() != "" && u.EscapedPath() != "/") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	ip, ipErr := netip.ParseAddr(u.Hostname())
	if strings.HasPrefix(u.Host, "[") {
		if ipErr != nil || !ip.Is6() || ip.Zone() != "" {
			return false
		}
	} else if strings.Contains(u.Hostname(), ":") {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && ipErr == nil && ip.IsLoopback())
}

// CloseIdleConnections closes idle connections without interrupting active requests.
// It is safe on a nil or uninitialized Client.
func (c *Client) CloseIdleConnections() {
	if c != nil && c.transport != nil {
		c.transport.CloseIdleConnections()
	}
}

func (c *Client) ready(ctx context.Context) error {
	if c == nil || c.transport == nil {
		return &ValidationError{"client", "must be initialized with NewClient"}
	}
	if ctx == nil {
		return &ValidationError{"context", "must be non-nil"}
	}
	if err := ctx.Err(); err != nil {
		return newNetworkError(err)
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body []byte, accept string, schema *responseSchema, result any) error {
	if err := c.ready(ctx); err != nil {
		return err
	}
	endpoint := c.base
	endpoint.Path, endpoint.RawQuery = path, query.Encode()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return &ValidationError{"request URL", "is invalid"}
	}
	// A non-rewindable reader prevents net/http from replaying requests on a
	// stale connection. HTTP/1.1 probes the empty GET reader and sends no body.
	request.Body = io.NopCloser(bytes.NewReader(body))
	request.GetBody = nil
	request.Header.Set("Accept", accept)
	if body != nil {
		request.Header.Set("Content-Type", jsonType)
	}
	// RoundTrip returns the first response, without interpreting Location.
	response, err := c.transport.RoundTrip(request)
	if err != nil {
		return exchangeError(ctx, err)
	}
	defer response.Body.Close()

	// A protocol switch hands the connection to its caller. Close it
	// immediately so no read on the upgraded stream can outlive the timeout.
	if response.StatusCode == http.StatusSwitchingProtocols {
		return &APIError{StatusCode: response.StatusCode}
	}
	if response.StatusCode != http.StatusOK {
		_, err := readBody(ctx, response.Body, errorLimit)
		return &APIError{StatusCode: response.StatusCode, cause: err}
	}
	values := response.Header.Values("Content-Type")
	if len(values) != 1 {
		return ErrContentType
	}
	contentType, _, err := mime.ParseMediaType(values[0])
	if err != nil || contentType != accept {
		return ErrContentType
	}

	data, err := readBody(ctx, response.Body, responseLimit)
	if err != nil {
		return err
	}
	data, err = validateResponse(ctx, data, schema)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return newNetworkError(err)
	}
	decodeErr := json.Unmarshal(data, result)
	if err := ctx.Err(); err != nil {
		return newNetworkError(err)
	}
	if decodeErr != nil {
		return &ResponseValidationError{"value cannot be represented by the response model"}
	}
	return nil
}

func readBody(ctx context.Context, body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, newNetworkError(ctxErr)
	}
	if int64(len(data)) > limit {
		return nil, ErrResponseTooLarge
	}
	if err != nil {
		return nil, exchangeError(ctx, err)
	}
	return data, nil
}
