package igaming

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func responseClient(t *testing.T, body string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", jsonType)
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func searchPayload(fields string) string {
	return "{" + fields + `,"total_results":0,"items":[]}`
}

func TestExactResponseKeys(t *testing.T) {
	for _, tc := range []struct {
		fields string
		valid  bool
	}{
		{`"query":"exact","Query":{}`, true},
		{`"Query":false,"query":"exact"`, true},
		{`"Query":false,"qUery":[{"label":1}],"":"extension","query":"exact"`, true},
		{`"\u0051uery":false,"\u0071uery":"exact"`, true},
		{`"Query":"alias"`, false},
		{`"query":"exact","query":"duplicate"`, false},
		{`"query":"exact","\u0071uery":"duplicate"`, false},
		{`"query":"exact","Query":{"key":1,"key":2}`, false},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			got, err := responseClient(t, searchPayload(tc.fields)).SearchGames(t.Context(), "")
			if tc.valid {
				if err != nil || got.Query != "exact" {
					t.Fatalf("query = %q, error = %v", got.Query, err)
				}
			} else if !errors.Is(err, ErrInvalidJSON) || got.Items != nil || got.Query != "" {
				t.Fatalf("result = %+v, error = %v", got, err)
			}
		})
	}
}

func TestExactNestedResponseKeys(t *testing.T) {
	body := `{"schema_version":"","generated_at":"","publisher":{"name":"publisher","website":"","Name":0},"source_catalogs":[],"source_sitemap":"","scope":"","coverage":{"NAME":{"query":1,"Query":2},"name":{"\u004eame":[true]}},"data_policy":{"Name":"one","name":"two"},"total_entries":0,"entries":[]}`
	got, err := responseClient(t, body).GetCatalog(t.Context())
	if err != nil || got.Publisher.Name != "publisher" ||
		string(got.Coverage["NAME"]) != `{"query":1,"Query":2}` ||
		string(got.Coverage["name"]) != `{"\u004eame":[true]}` ||
		got.DataPolicy["Name"] != "one" || got.DataPolicy["name"] != "two" {
		t.Fatalf("result = %+v, error = %v", got, err)
	}
	body = `{"total_providers":1,"providers":[{"provider_id":"demo","name":"Demo","name_ru":null,"Name_RU":"alias","entry_type":"provider_brand_or_software_system","website_slug":"","source_url":"","profile_url":null,"profile_url_ru":null,"logo_url":null,"catalog_card_positions_en":[],"catalog_card_positions_ru":[],"listing_checked_at":"","profile_check":{"HTTP_Status":"alias","http_status":2e2,"final_url":null,"checked_at":""}}]}`
	providers, err := responseClient(t, body).ListProviders(t.Context())
	if err != nil || len(providers.Providers) != 1 {
		t.Fatalf("result = %+v, error = %v", providers, err)
	}
	provider := providers.Providers[0]
	profile, present := provider.ProfileCheck.Value()
	status, valid := profile.HTTPStatus.Value()
	if _, populated := provider.NameRU.Value(); populated || !provider.NameRU.Present() || !present || !valid || status != 200 {
		t.Fatalf("nullable fields changed: %+v", provider)
	}
}

func TestResponseUnicode(t *testing.T) {
	for _, tc := range []struct {
		encoded, decoded string
		valid            bool
	}{
		{`\uD83D\uDE00`, "😀", true},
		{"Київ 😀", "Київ 😀", true},
		{"�", "�", true},
		{`\ufffd`, "�", true},
		{`\\uD800`, `\uD800`, true},
		{`\ud800`, "", false},
		{`\udc00`, "", false},
		{`\ud800\u0041`, "", false},
		{`\ud800\ud801`, "", false},
		{`\udc00\ud800`, "", false},
		{`\ud800\\udc00`, "", false},
	} {
		t.Run(tc.encoded, func(t *testing.T) {
			quoted := `"` + tc.encoded + `"`
			want, _ := json.Marshal(tc.decoded)
			for _, fields := range []string{`"query":` + quoted, `"query":` + string(want) + "," + quoted + ":null"} {
				got, err := responseClient(t, searchPayload(fields)).SearchGames(t.Context(), "")
				if tc.valid && (err != nil || got.Query != tc.decoded) || !tc.valid && !errors.Is(err, ErrInvalidJSON) {
					t.Fatalf("query = %q, error = %v", got.Query, err)
				}
			}
		})
	}
}

func TestResponseNumberRepresentation(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
		valid bool
	}{
		{"-9223372036854775808", -9223372036854775808, true},
		{"9223372036854775807", 9223372036854775807, true},
		{"9223372036854775807.0", 9223372036854775807, true},
		{"-9.223372036854775808e18", -9223372036854775808, true},
		{"9007199254740993", 9007199254740993, true},
		{"9.007199254740993e15", 9007199254740993, true},
		{"9223372036854775808", 0, false},
		{"-9223372036854775809", 0, false},
		{"1e-999", 0, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			body := fmt.Sprintf(`{"query":"","items":[],"total_results":%s}`, tc.input)
			got, err := responseClient(t, body).SearchGames(t.Context(), "")
			if tc.valid && (err != nil || got.TotalResults != tc.want) || !tc.valid && !errors.Is(err, ErrInvalidJSON) {
				t.Fatalf("result = %+v, error = %v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		input string
		want  float64
		valid bool
	}{
		{"1e999", 0, false}, {"1e-999", 0, true}, {"5e-324", 5e-324, true},
		{"0.125", 0.125, true}, {"1.25e-1", 0.125, true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			body := fmt.Sprintf(`{"wagering_type":"bonus_only","total_turnover_required":%s,"house_edge_percent":0,"expected_theoretical_ggr":0,"player_expected_value_ev":0,"is_profitable_for_operator":false}`, tc.input)
			got, err := responseClient(t, body).CalculateWagering(t.Context(), WageringRequest{
				DepositAmount: 1, WageringMultiplier: 1, SlotRTPPercent: 100,
			})
			if tc.valid && (err != nil || got.TotalTurnoverRequired != tc.want) ||
				!tc.valid && (!errors.Is(err, ErrInvalidJSON) || got != (WageringCalculationResponse{})) {
				t.Fatalf("result = %+v, error = %v", got, err)
			}
		})
	}
}

func TestResponseResourceBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"exact body limit", sizedResponse(), nil},
		{"over body limit", sizedResponse() + " ", ErrResponseTooLarge},
		{"exact depth limit", deepResponse(9999), nil},
		{"over depth limit", deepResponse(10000), ErrInvalidJSON},
		{"many keys", wideResponse(), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := responseClient(t, tc.body).SearchGames(t.Context(), "")
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestResponseCanceledAfterRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := readerFunc(func([]byte) (int, error) {
		cancel()
		return 0, io.EOF
	})
	if _, err := readBody(ctx, reader, responseLimit); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestResponseValidationDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Time{})
	defer cancel()
	data := []byte(searchPayload(`"query":"exact"`))
	if got, err := validateResponse(ctx, data, gameSearchResponseSchema); got != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("result = %q, error = %v", got, err)
	}
}

func TestResponseCanceledAfterDecode(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := responseClient(t, searchPayload(`"query":"exact"`))
	result := decodeFunc(func([]byte) error { cancel(); return nil })
	err := client.do(ctx, http.MethodGet, "/v1/games/search", nil, nil, jsonType, gameSearchResponseSchema,
		&result)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

type decodeFunc func([]byte) error

func (f decodeFunc) UnmarshalJSON(data []byte) error { return f(data) }

func BenchmarkResponseDecode(b *testing.B) {
	for _, tc := range []struct{ name, body string }{
		{"body_limit", sizedResponse()}, {"depth_limit", deepResponse(9999)}, {"10000_keys", wideResponse()},
	} {
		b.Run(tc.name, func(b *testing.B) {
			data := []byte(tc.body)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				valid, err := validateResponse(b.Context(), data, gameSearchResponseSchema)
				if err != nil {
					b.Fatal(err)
				}
				var result GameSearchResponse
				if err := json.Unmarshal(valid, &result); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func sizedResponse() string {
	empty := searchPayload(`"query":""`)
	return searchPayload(`"query":"` + strings.Repeat("x", responseLimit-len(empty)) + `"`)
}

func deepResponse(depth int) string {
	return searchPayload(`"query":"","extra":` + strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth))
}

func wideResponse() string {
	var fields strings.Builder
	fields.WriteString(`"query":""`)
	for i := range 10000 {
		fmt.Fprintf(&fields, `,"extra_%d":null`, i)
	}
	return searchPayload(fields.String())
}
