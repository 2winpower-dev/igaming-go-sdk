package igaming_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.2wpower.com/igaming"
)

func TestComplianceValidation(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"empty object", complianceFixture, `{}`},
		{"missing required nullable", `,"data_as_of":null`, ""},
		{"null non-nullable", `"regulators":{"recorded_name":"Example"}`, `"regulators":null`},
		{"unsupported version", `"schema_version":"1.0"`, `"schema_version":"2.0"`},
		{"duplicate", `"schema_version":"1.0"`, `"schema_version":"1.0","schema_version":"1.0"`},
		{"duplicate nested", `"kind":"reference_snapshot"`, `"kind":"reference_snapshot","k\u0069nd":"reference_snapshot"`},
		{"case alias", `"kind":"reference_snapshot"`, `"kind":"reference_snapshot","Kind":"reference_snapshot"`},
		{"provenance kind", "reference_snapshot", "live"},
		{"provenance URL", "https://example.com/br", "http://example.com/br"},
		{"provenance date", `"data_as_of":null`, `"data_as_of":"2026-02-30"`},
		{"bad source URL", "https://example.com/source", "https://example.com/white space"},
		{"short source title", `"title":"Example"`, `"title":""`},
		{"long regulator name", `"recorded_name":"Example"`, `"recorded_name":"` + strings.Repeat("ä", 257) + `"`},
		{"too many sources", `{"title":"Example","url":"https://example.com/source"}`, strings.Repeat(`{"title":"Example","url":"https://example.com/source"},`, 8) + `{"title":"Example","url":"https://example.com/source"}`},
		{"unknown nested field", `"recorded_status":"Example"`, `"recorded_status":"Example","unexpected":true`},
		{"unknown top-level field", `"schema_version":"1.0"`, `"schema_version":"1.0","unexpected":true`},
		{"malformed nested object", `{"recorded_name":"Example"}`, `{"recorded_name":}`},
		{"incorrect type", `"crypto_allowed":false`, `"crypto_allowed":0`},
		{"fractional age", `"legal_gambling_age":18`, `"legal_gambling_age":18.5`},
		{"negative age", `"legal_gambling_age":18`, `"legal_gambling_age":-1`},
		{"negative tax rate", `"reported_tax_ggr_percent":0`, `"reported_tax_ggr_percent":-1e-999`},
		{"incorrect notice", "Informational reference snapshot.", "Example notice."},
		{"integer overflow", `"legal_gambling_age":18`, `"legal_gambling_age":9223372036854775808`},
		{"float overflow", `"reported_tax_ggr_percent":0`, `"reported_tax_ggr_percent":1e999`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(complianceFixture, tc.before) {
				t.Fatal("invalid test mutation")
			}
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", igaming.ComplianceReportMediaType)
				io.WriteString(w, strings.Replace(complianceFixture, tc.before, tc.after, 1))
			}, 0)
			got, err := c.GetComplianceReport(t.Context(), "BR")
			var invalid *igaming.ResponseValidationError
			if !errors.As(err, &invalid) || !errors.Is(err, igaming.ErrInvalidJSON) || !reflect.DeepEqual(got, igaming.ComplianceReport{}) {
				t.Fatalf("result = %+v, error = %v", got, err)
			}
		})
	}
}

func TestOtherResponseValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		call       func(*igaming.Client, context.Context) (any, error)
		zero       any
	}{
		{"missing GEO field", `{}`, func(c *igaming.Client, ctx context.Context) (any, error) { return c.GetGeoProfile(ctx, "BR") }, igaming.GeoResponse{}},
		{"missing nullable provider field", strings.Replace(providerFixture, `"logo_url":null,`, "", 1), func(c *igaming.Client, ctx context.Context) (any, error) { return c.ListProviders(ctx) }, igaming.ProviderListResponse{}},
		{"invalid catalog entry enum", strings.Replace(catalogFixture, `"game_category"`, `"unknown"`, 1), func(c *igaming.Client, ctx context.Context) (any, error) { return c.GetCatalog(ctx) }, igaming.CatalogResponse{}},
		{"null search items", `{"query":"","total_results":0,"items":null}`, func(c *igaming.Client, ctx context.Context) (any, error) { return c.SearchGames(ctx, "") }, igaming.GameSearchResponse{}},
		{"invalid wagering enum", strings.Replace(wageringFixture, `"bonus_only"`, `"unknown"`, 1), func(c *igaming.Client, ctx context.Context) (any, error) {
			return c.CalculateWagering(ctx, igaming.WageringRequest{DepositAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 100})
		}, igaming.WageringCalculationResponse{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, tc.body)
			}, 0)
			result, err := tc.call(c, t.Context())
			var invalid *igaming.ResponseValidationError
			if !errors.As(err, &invalid) || !reflect.DeepEqual(result, tc.zero) {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
		})
	}
}

func TestWageringValidBoundaries(t *testing.T) {
	for _, request := range []igaming.WageringRequest{
		{DepositAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 100},
		{BonusAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 96, WageringType: igaming.BonusOnly},
		{DepositAmount: 1, BonusAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 96, WageringType: igaming.DepositPlusBonus},
	} {
		t.Run(fmt.Sprintf("%g/%g/%s", request.DepositAmount, request.BonusAmount, request.WageringType), func(t *testing.T) {
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				var fields map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				if request.WageringType == "" {
					if _, ok := fields["wagering_type"]; ok {
						t.Error("default should be selected by omitting wagering_type")
					}
				} else if string(fields["wagering_type"]) != fmt.Sprintf("%q", request.WageringType) {
					t.Errorf("unexpected wagering type: %s", fields["wagering_type"])
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, wageringFixture)
			}, 0)
			if _, err := c.CalculateWagering(t.Context(), request); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSafeClientStates(t *testing.T) {
	valid, err := igaming.NewClient(igaming.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var nilClient *igaming.Client
	var zero igaming.Client
	calls := []func(*igaming.Client, context.Context) error{
		func(c *igaming.Client, ctx context.Context) error { _, err := c.GetGeoProfile(ctx, "BR"); return err },
		func(c *igaming.Client, ctx context.Context) error { _, err := c.ListProviders(ctx); return err },
		func(c *igaming.Client, ctx context.Context) error { _, err := c.GetCatalog(ctx); return err },
		func(c *igaming.Client, ctx context.Context) error { _, err := c.SearchGames(ctx, "test"); return err },
		func(c *igaming.Client, ctx context.Context) error {
			_, err := c.CalculateWagering(ctx, igaming.WageringRequest{})
			return err
		},
		func(c *igaming.Client, ctx context.Context) error {
			_, err := c.GetComplianceReport(ctx, "BR")
			return err
		},
	}
	for _, c := range []*igaming.Client{nilClient, &zero, new(igaming.Client), valid} {
		c.CloseIdleConnections()
		for _, call := range calls {
			var ctx context.Context
			field := "context"
			if c != valid {
				ctx = t.Context()
				field = "client"
			}
			var invalid *igaming.ValidationError
			if err := call(c, ctx); !errors.As(err, &invalid) || invalid.Field != field {
				t.Fatalf("unexpected error: %v", err)
			}
		}
	}
}

func TestSearchCancellationAndLongQuery(t *testing.T) {
	query := strings.Repeat("a+", 300)
	var calls atomic.Int32
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("q") != query {
			t.Error("search query did not round trip")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, emptySearchFixture)
	}, 0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.SearchGames(ctx, "\xff"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation did not precede validation: %v", err)
	}
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := c.SearchGames(expired, query); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	if _, err := c.SearchGames(t.Context(), query); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("%d network calls", calls.Load())
	}
}

func TestNullableTransitions(t *testing.T) {
	var holder struct {
		Value igaming.Nullable[int] `json:"value"`
	}
	for _, tc := range []struct {
		body           string
		want           int
		valid, failure bool
	}{
		{`{"value":3}`, 3, true, false},
		{`{"value":null}`, 0, false, false},
		{`{"value":0}`, 0, true, false},
		{`{"value":7}`, 7, true, false},
		{`{}`, 7, true, false},
		{`{"value":"invalid"}`, 7, true, true},
	} {
		if err := json.Unmarshal([]byte(tc.body), &holder); (err != nil) != tc.failure {
			t.Fatalf("%s: %v", tc.body, err)
		}
		if got, valid := holder.Value.Value(); got != tc.want || valid != tc.valid || !holder.Value.Present() {
			t.Fatalf("%s: got %d, %v", tc.body, got, valid)
		}
	}
}

func TestReportNotAcceptable(t *testing.T) {
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/compliance-report" || r.Header.Get("Accept") != igaming.ComplianceReportMediaType {
			t.Error("wrong path or accept")
		}
		w.WriteHeader(http.StatusNotAcceptable)
	}, 0)
	_, err := c.GetComplianceReport(t.Context(), "BR")
	var status *igaming.APIError
	if !errors.As(err, &status) || status.StatusCode != 406 {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTransportPrivacy(t *testing.T) {
	const marker = "audit-marker"
	for _, mode := range []string{"malformed location", "protocol switch", "truncated body", "oversized headers"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch mode {
				case "malformed location":
					w.Header().Set("Location", "http://[invalid/"+r.URL.Query().Get("q"))
					w.WriteHeader(http.StatusFound)
					io.WriteString(w, marker)
				case "protocol switch":
					w.Header().Set("Connection", "Upgrade")
					w.Header().Set("Upgrade", "example")
					w.WriteHeader(http.StatusSwitchingProtocols)
					w.(http.Flusher).Flush()
				case "truncated body":
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", "256")
					io.WriteString(w, marker)
				case "oversized headers":
					w.Header().Set("X-Example", strings.Repeat(marker, 6000))
					io.WriteString(w, emptySearchFixture)
				}
			}, 0)
			_, err := c.SearchGames(t.Context(), marker)
			if err == nil || calls.Load() != 1 {
				t.Fatalf("error = %v, requests = %d", err, calls.Load())
			}
			for cause := err; cause != nil; cause = errors.Unwrap(cause) {
				message := cause.Error()
				for _, sensitive := range []string{marker, "http://", "127.0.0.1", "X-Example", "Location"} {
					if strings.Contains(message, sensitive) {
						t.Fatalf("unsafe %T in the error chain", cause)
					}
				}
			}
			switch mode {
			case "malformed location":
				var api *igaming.APIError
				if !errors.As(err, &api) || api.StatusCode != 302 {
					t.Fatalf("status lost: %v", err)
				}
			case "protocol switch":
				var api *igaming.APIError
				if !errors.As(err, &api) || api.StatusCode != 101 {
					t.Fatalf("status lost: %v", err)
				}
			default:
				var network *igaming.NetworkError
				if !errors.As(err, &network) {
					t.Fatalf("wrong error type: %v", err)
				}
			}
		})
	}
}

func TestRejectLegacyTLS(t *testing.T) {
	versions := make(chan []uint16, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("legacy TLS request reached HTTP handler") }))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS11, MaxVersion: tls.VersionTLS11,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			versions <- append([]uint16(nil), hello.SupportedVersions...)
			return nil, nil
		}}
	server.StartTLS()
	defer server.Close()
	client, err := igaming.NewClient(igaming.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	_, err = client.GetCatalog(t.Context())
	var network *igaming.NetworkError
	if !errors.As(err, &network) {
		t.Fatalf("expected TLS failure: %v", err)
	}
	select {
	case offered := <-versions:
		if len(offered) == 0 {
			t.Fatal("no TLS versions offered")
		}
		for _, v := range offered {
			if v < tls.VersionTLS12 {
				t.Fatalf("legacy TLS version offered: %x", v)
			}
		}
	default:
		t.Fatal("server received no TLS handshake")
	}
}

func TestNoCookies(t *testing.T) {
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("client sent a cookie")
		}
		http.SetCookie(w, &http.Cookie{Name: "audit", Value: "example"})
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, emptyProvidersFixture)
	}, 0)
	for range 2 {
		if _, err := c.ListProviders(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPostConnectionNotReplayed(t *testing.T) {
	var calls atomic.Int32
	firstPeer := make(chan string, 1)
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			firstPeer <- r.RemoteAddr
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, emptyProvidersFixture)
		case 2:
			if first := <-firstPeer; r.RemoteAddr != first {
				t.Error("connection was not reused")
			}
			if r.Method != http.MethodPost {
				t.Errorf("unexpected method %s", r.Method)
			}
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Error(err)
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
		default:
			t.Error("POST was replayed")
		}
	}, 0)
	if _, err := c.ListProviders(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, err := c.CalculateWagering(t.Context(), igaming.WageringRequest{DepositAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 100})
	var network *igaming.NetworkError
	if !errors.As(err, &network) || calls.Load() != 2 {
		t.Fatalf("err = %v, requests = %d", err, calls.Load())
	}
}

func TestIntegralJSONNumbers(t *testing.T) {
	for _, number := range []string{"18.00", "1.8e1", "1800E-2", "0.018e3"} {
		t.Run(number, func(t *testing.T) {
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", igaming.ComplianceReportMediaType)
				body := strings.Replace(complianceFixture, `"legal_gambling_age":18`, `"legal_gambling_age" : `+number, 1)
				io.WriteString(w, body)
			}, 0)
			report, err := c.GetComplianceReport(t.Context(), "BR")
			if err != nil || report.Restrictions.LegalGamblingAge != 18 {
				t.Fatalf("got %d, %v", report.Restrictions.LegalGamblingAge, err)
			}
		})
	}
}
