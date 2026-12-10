package igaming_test

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.2wpower.com/igaming"
)

func localClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *igaming.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := igaming.NewClient(igaming.Config{BaseURL: server.URL, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func TestOperations(t *testing.T) {
	const search = "slot & café+/?#"
	const report = igaming.ComplianceReportMediaType
	type operation struct {
		method, path, query, mime, response string
		check                               func(*testing.T, *igaming.Client)
	}
	cases := []operation{
		{"GET", "/v1/geo", "country=BR", "application/json", geoFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.GetGeoProfile(t.Context(), "br")
			if err != nil || got.CountryCode != "BR" || got.Currency.Code != "BRL" {
				t.Fatalf("geo = %+v, %v", got, err)
			}
		}},
		{"GET", "/v1/providers", "", "application/json", providerFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.ListProviders(t.Context())
			if err != nil || got.TotalProviders != 1 || len(got.Providers) != 1 {
				t.Fatalf("providers = %+v, %v", got, err)
			}
			p := got.Providers[0]
			_, ruValid := p.NameRU.Value()
			slug, slugValid := p.WebsiteSlug.Value()
			profile, profileValid := p.ProfileCheck.Value()
			status, statusValid := profile.HTTPStatus.Value()
			if p.ProviderID != "demo" || !p.NameRU.Present() || ruValid || !slugValid || slug != "" ||
				!p.LogoURL.Present() || !profileValid || !statusValid || status != 0 {
				t.Fatalf("unexpected nullable states: %+v", p)
			}
		}},
		{"GET", "/v1/catalog", "", "application/json", catalogFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.GetCatalog(t.Context())
			if err != nil || len(got.Entries) != 1 || got.Entries[0].EntryType != igaming.EntryGameCategory || string(got.Coverage["count"]) != "1" {
				t.Fatalf("catalog = %+v, %v", got, err)
			}
		}},
		{"GET", "/v1/games/search", "q=slot+%26+caf%C3%A9%2B%2F%3F%23", "application/json", searchFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.SearchGames(t.Context(), search)
			if err != nil || len(got.Items) != 1 || got.Items[0].Provider.ID != "demo" || got.Items[0].RTPDefaultPercent != 96.2 {
				t.Fatalf("search = %+v, %v", got, err)
			}
		}},
		{"GET", "/v1/games/search", "q=", "application/json", emptySearchFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.SearchGames(t.Context(), "")
			if err != nil || got.Items == nil {
				t.Fatalf("empty query = %+v, %v", got, err)
			}
		}},
		{"POST", "/v1/calculate/wagering", "", "application/json", wageringFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.CalculateWagering(t.Context(), igaming.WageringRequest{BonusAmount: 100, WageringMultiplier: 35, SlotRTPPercent: 96.2})
			if err != nil || got.TotalTurnoverRequired != 3500 || got.WageringType != igaming.BonusOnly {
				t.Fatalf("wagering = %+v, %v", got, err)
			}
		}},
		{"GET", "/v1/compliance-report", "country=BR", report, complianceFixture, func(t *testing.T, c *igaming.Client) {
			got, err := c.GetComplianceReport(t.Context(), "bR")
			if err != nil {
				t.Fatal(err)
			}
			rate, ok := got.Taxation.ReportedTaxGGRPercent.Value()
			_, dateValid := got.Provenance.DataAsOf.Value()
			if got.Jurisdiction.CountryCode != "BR" || !ok || rate != 0 || dateValid || !got.Provenance.DataAsOf.Present() {
				t.Fatalf("report = %+v", got)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.path+"?"+tc.query, func(t *testing.T) {
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.method || r.URL.Path != tc.path || r.URL.RawQuery != tc.query || r.Header.Get("Accept") != tc.mime {
					t.Errorf("unexpected request: %s %s Accept=%s", r.Method, r.URL, r.Header.Get("Accept"))
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				if tc.method == "POST" {
					const want = `{"deposit_amount":0,"bonus_amount":100,"wagering_multiplier":35,"slot_rtp_percent":96.2}`
					if string(body) != want || r.Header.Get("Content-Type") != "application/json" {
						t.Errorf("POST body = %s, Content-Type = %q", body, r.Header.Get("Content-Type"))
					}
				} else if len(body) != 0 || r.Header.Get("Content-Type") != "" || len(r.TransferEncoding) != 0 {
					t.Errorf("unexpected GET body or framing")
				}
				w.Header().Set("Content-Type", tc.mime+"; charset=utf-8")
				io.WriteString(w, tc.response)
			}, 0)
			tc.check(t, c)
		})
	}
}

func TestValidation(t *testing.T) {
	var calls atomic.Int32
	client := localClient(t, func(http.ResponseWriter, *http.Request) { calls.Add(1) }, 0)
	requireValidation := func(t *testing.T, err error) {
		t.Helper()
		var problem *igaming.ValidationError
		if !errors.As(err, &problem) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
	}
	for _, country := range []string{"", "A", "AAA", "B1", " BR", "Å", "ſR"} {
		t.Run("country/"+country, func(t *testing.T) {
			_, err := client.GetGeoProfile(t.Context(), country)
			requireValidation(t, err)
			_, err = client.GetComplianceReport(t.Context(), country)
			requireValidation(t, err)
		})
	}
	_, err := client.SearchGames(t.Context(), "\xff")
	requireValidation(t, err)
	for name, change := range map[string]func(*igaming.WageringRequest){
		"deposit":             func(r *igaming.WageringRequest) { r.DepositAmount = -1 },
		"both zero":           func(r *igaming.WageringRequest) { r.DepositAmount = 0 },
		"zero multiplier":     func(r *igaming.WageringRequest) { r.WageringMultiplier = 0 },
		"negative multiplier": func(r *igaming.WageringRequest) { r.WageringMultiplier = -1 },
		"bonus":               func(r *igaming.WageringRequest) { r.BonusAmount = -1 },
		"nan":                 func(r *igaming.WageringRequest) { r.WageringMultiplier = math.NaN() },
		"infinity":            func(r *igaming.WageringRequest) { r.DepositAmount = math.Inf(1) },
		"negative infinity":   func(r *igaming.WageringRequest) { r.BonusAmount = math.Inf(-1) },
		"RTP zero":            func(r *igaming.WageringRequest) { r.SlotRTPPercent = 0 },
		"RTP high":            func(r *igaming.WageringRequest) { r.SlotRTPPercent = 101 },
		"enum":                func(r *igaming.WageringRequest) { r.WageringType = "unknown" },
	} {
		t.Run("wagering/"+name, func(t *testing.T) {
			request := igaming.WageringRequest{DepositAmount: 100, WageringMultiplier: 35, SlotRTPPercent: 96.2}
			change(&request)
			_, err := client.CalculateWagering(t.Context(), request)
			requireValidation(t, err)
		})
	}
	if calls.Load() != 0 {
		t.Fatal("invalid requests reached the server")
	}
}

func TestClientConfig(t *testing.T) {
	for _, base := range []string{"", "https://example.com/", "http://127.0.0.1:8080", "http://[::1]", "http://[::ffff:127.0.0.1]"} {
		client, err := igaming.NewClient(igaming.Config{BaseURL: base})
		if err != nil {
			t.Fatalf("%q: %v", base, err)
		}
		client.CloseIdleConnections()
	}
	for _, base := range []string{"/relative", "ftp://example.com", "https:///", "http://example.com", "http://localhost",
		"https://user:password@example.com", "https://example.com?", "https://example.com#", "https://example.com/path",
		"https://example.com/%2F", "https://example.com:0", "https://example.com:65536", "https://example.com:",
		"https://example.com:abc", "https://[example.com]", "http://[fe80::1%25eth0]", "http://[::ffff:192.0.2.1]", "http://127.1", "http://2130706433"} {
		t.Run(base, func(t *testing.T) {
			_, err := igaming.NewClient(igaming.Config{BaseURL: base})
			var invalid *igaming.ValidationError
			if !errors.As(err, &invalid) || strings.Contains(err.Error(), "password") {
				t.Fatalf("unexpected config error: %v", err)
			}
		})
	}
	if _, err := igaming.NewClient(igaming.Config{Timeout: -time.Second}); err == nil {
		t.Fatal("negative timeout accepted")
	}
}

func TestHTTPStatus(t *testing.T) {
	for _, status := range []int{201, 400, 404, 406, 414, 422, 429, 500, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				io.WriteString(w, `{"detail":"sensitive content"}`)
			}, 0)
			_, err := client.GetGeoProfile(t.Context(), "BR")
			var api *igaming.APIError
			if !errors.As(err, &api) || api.StatusCode != status || strings.Contains(err.Error(), "sensitive") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestResponses(t *testing.T) {
	for _, tc := range []struct {
		name, mime, body string
		status           int
		gzip, chunked    bool
		want             error
	}{
		{"wrong report type", "application/json", "{}", 200, false, false, igaming.ErrContentType},
		{"malformed media type", "application/vnd.2wpower.compliance-report+json; wrong", "{}", 200, false, false, igaming.ErrContentType},
		{"broken JSON", igaming.ComplianceReportMediaType, `{"sensitive":`, 200, false, false, igaming.ErrInvalidJSON},
		{"trailing JSON", igaming.ComplianceReportMediaType, `{} {}`, 200, false, false, igaming.ErrInvalidJSON},
		{"invalid UTF-8", igaming.ComplianceReportMediaType, "{\"notice\":\"\xff\"}", 200, false, false, igaming.ErrInvalidJSON},
		{"null response", igaming.ComplianceReportMediaType, `null`, 200, false, false, igaming.ErrInvalidJSON},
		{"type mismatch", igaming.ComplianceReportMediaType, `{"schema_version":5}`, 200, false, false, igaming.ErrInvalidJSON},
		{"valid gzip", igaming.ComplianceReportMediaType, complianceFixture, 200, true, false, nil},
		{"at limit", igaming.ComplianceReportMediaType, complianceFixture + strings.Repeat(" ", (2<<20)-len(complianceFixture)), 200, false, true, nil},
		{"oversize fixed length", igaming.ComplianceReportMediaType, strings.Repeat(" ", (2<<20)+1), 200, false, false, igaming.ErrResponseTooLarge},
		{"oversize chunked", igaming.ComplianceReportMediaType, strings.Repeat(" ", (2<<20)+1), 200, false, true, igaming.ErrResponseTooLarge},
		{"oversize decoded gzip", igaming.ComplianceReportMediaType, strings.Repeat(" ", (2<<20)+1), 200, true, false, igaming.ErrResponseTooLarge},
		{"oversize API error", "application/json", strings.Repeat(" ", (16<<10)+1), 429, false, true, igaming.ErrResponseTooLarge},
		{"oversize gzip API error", "application/json", strings.Repeat(" ", (16<<10)+1), 429, true, false, igaming.ErrResponseTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.mime)
				if tc.gzip {
					w.Header().Set("Content-Encoding", "gzip")
				} else if !tc.chunked {
					w.Header().Set("Content-Length", fmt.Sprint(len(tc.body)))
				}
				w.WriteHeader(tc.status)
				if tc.chunked {
					w.(http.Flusher).Flush()
				}
				if tc.gzip {
					compressed := gzip.NewWriter(w)
					io.WriteString(compressed, tc.body)
					compressed.Close()
					return
				}
				io.WriteString(w, tc.body)
			}, 0)
			_, err := client.GetComplianceReport(t.Context(), "BR")
			if !errors.Is(err, tc.want) || (err != nil && strings.Contains(err.Error(), "sensitive")) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.status != 200 {
				var api *igaming.APIError
				if !errors.As(err, &api) || api.StatusCode != tc.status {
					t.Fatalf("HTTP status lost: %v", err)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	started := make(chan struct{})
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}, 0)
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	done := make(chan error, 1)
	go func() { _, err := client.ListProviders(ctx); done <- err }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("request finished before cancellation: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
	cause := errors.New("private cancellation reason")
	cancel(cause)
	err := <-done
	var network *igaming.NetworkError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &network) {
		t.Fatalf("unexpected error: %v", err)
	}
	if !errors.Is(network.Unwrap(), context.Canceled) || errors.Is(err, cause) {
		t.Fatalf("unexpected cancellation error chain: %v", err)
	}
}

func TestTimeout(t *testing.T) {
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}, 100*time.Millisecond)
	_, err := client.SearchGames(t.Context(), "sensitive query")
	var timeout net.Error
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("unexpected timeout: %v", err)
	}
}

func TestRedirect(t *testing.T) {
	var calls atomic.Int32
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/v1/providers" {
			http.Redirect(w, r, "/other", http.StatusFound)
			return
		}
		t.Error("redirect was followed")
	}, 0)
	_, err := c.ListProviders(t.Context())
	var api *igaming.APIError
	if !errors.As(err, &api) || api.StatusCode != 302 || calls.Load() != 1 {
		t.Fatalf("unexpected redirect outcome: %v", err)
	}
}

func TestConcurrentRequests(t *testing.T) {
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, providerFixture)
	}, 0)
	var group sync.WaitGroup
	for range 24 {
		group.Add(1)
		go func() {
			defer group.Done()
			got, err := client.ListProviders(t.Context())
			if err != nil || got.TotalProviders != 1 {
				t.Errorf("providers = %+v, %v", got, err)
			}
		}()
	}
	group.Wait()
}

func TestConnectionReuseWithoutReplay(t *testing.T) {
	var calls atomic.Int32
	firstPeer := make(chan string, 1)
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			firstPeer <- r.RemoteAddr
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, emptyProvidersFixture)
		case 2:
			if first := <-firstPeer; r.RemoteAddr != first {
				t.Errorf("connection was not reused: %s vs %s", r.RemoteAddr, first)
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
		default:
			t.Error("request replayed")
		}
	}, 0)
	if _, err := client.ListProviders(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListProviders(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("requests = %d", calls.Load())
	}
}

func TestTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("untrusted TLS server received request") }))
	defer server.Close()
	client, err := igaming.NewClient(igaming.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	_, err = client.GetCatalog(t.Context())
	var network *igaming.NetworkError
	if !errors.As(err, &network) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNullableJSON(t *testing.T) {
	var report igaming.ComplianceReport
	err := json.Unmarshal([]byte(`{"taxation":{"reported_tax_ggr_percent":0,"basis":null}}`), &report)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(report.Taxation)
	if err != nil || string(data) != `{"reported_tax_ggr_percent":0,"basis":null}` {
		t.Fatalf("marshal = %s, %v", data, err)
	}
	data, err = json.Marshal(igaming.Taxation{})
	if err != nil || string(data) != "{}" {
		t.Fatalf("marshal missing fields = %s, %v", data, err)
	}
	if err := json.Unmarshal([]byte(`{"reported_tax_ggr_percent":"invalid"}`), &report.Taxation); err == nil {
		t.Fatal("invalid number accepted")
	}
}
