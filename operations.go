package igaming

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

func countryQuery(country string) (url.Values, error) {
	if len(country) == 2 {
		upper := strings.ToUpper(country)
		if len(upper) == 2 && country[0] < 128 && country[1] < 128 &&
			upper[0] >= 'A' && upper[0] <= 'Z' && upper[1] >= 'A' && upper[1] <= 'Z' {
			return url.Values{"country": {upper}}, nil
		}
	}
	return nil, &ValidationError{"country", "must contain exactly two ASCII letters"}
}

// GetGeoProfile returns the reference market profile for a country code.
func (c *Client) GetGeoProfile(ctx context.Context, country string) (GeoResponse, error) {
	if err := c.ready(ctx); err != nil {
		return GeoResponse{}, err
	}
	query, err := countryQuery(country)
	if err != nil {
		return GeoResponse{}, err
	}
	return get[GeoResponse](ctx, c, "/v1/geo", query, jsonType, geoResponseSchema)
}

// ListProviders returns the provider records in the website export.
func (c *Client) ListProviders(ctx context.Context) (ProviderListResponse, error) {
	return get[ProviderListResponse](ctx, c, "/v1/providers", nil, jsonType, providerListResponseSchema)
}

// GetCatalog returns the full website catalog.
func (c *Client) GetCatalog(ctx context.Context) (CatalogResponse, error) {
	return get[CatalogResponse](ctx, c, "/v1/catalog", nil, jsonType, catalogResponseSchema)
}

// SearchGames searches by title, provider or category. An empty query returns all games.
func (c *Client) SearchGames(ctx context.Context, query string) (GameSearchResponse, error) {
	if err := c.ready(ctx); err != nil {
		return GameSearchResponse{}, err
	}
	if !utf8.ValidString(query) {
		return GameSearchResponse{}, &ValidationError{"q", "must be valid UTF-8"}
	}
	return get[GameSearchResponse](ctx, c, "/v1/games/search", url.Values{"q": {query}}, jsonType, gameSearchResponseSchema)
}

// CalculateWagering returns theoretical wagering results for the specified inputs.
func (c *Client) CalculateWagering(ctx context.Context, request WageringRequest) (WageringCalculationResponse, error) {
	if err := c.ready(ctx); err != nil {
		return WageringCalculationResponse{}, err
	}
	if err := request.validate(); err != nil {
		return WageringCalculationResponse{}, err
	}
	body, err := json.Marshal(request)
	if err != nil {
		return WageringCalculationResponse{}, err
	}
	var result WageringCalculationResponse
	if err := c.do(ctx, http.MethodPost, "/v1/calculate/wagering", nil, body, jsonType, wageringCalculationResponseSchema, &result); err != nil {
		return WageringCalculationResponse{}, err
	}
	return result, nil
}

func (r WageringRequest) validate() error {
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"deposit_amount", r.DepositAmount}, {"bonus_amount", r.BonusAmount},
		{"wagering_multiplier", r.WageringMultiplier}, {"slot_rtp_percent", r.SlotRTPPercent},
	} {
		if math.IsNaN(field.value) || math.IsInf(field.value, 0) {
			return &ValidationError{field.name, "must be a finite number"}
		}
	}
	switch {
	case r.DepositAmount < 0:
		return &ValidationError{"deposit_amount", "must be non-negative"}
	case r.BonusAmount < 0:
		return &ValidationError{"bonus_amount", "must be non-negative"}
	case r.DepositAmount == 0 && r.BonusAmount == 0:
		return &ValidationError{"deposit_amount and bonus_amount", "must include a positive amount"}
	case r.WageringMultiplier <= 0:
		return &ValidationError{"wagering_multiplier", "must be positive"}
	case r.SlotRTPPercent <= 0 || r.SlotRTPPercent > 100:
		return &ValidationError{"slot_rtp_percent", "must be greater than 0 and at most 100"}
	case r.WageringType != "" && r.WageringType != BonusOnly && r.WageringType != DepositPlusBonus:
		return &ValidationError{"wagering_type", "must be bonus_only or deposit_plus_bonus"}
	}
	return nil
}

// GetComplianceReport returns the informational compliance report for a country code.
func (c *Client) GetComplianceReport(ctx context.Context, country string) (ComplianceReport, error) {
	if err := c.ready(ctx); err != nil {
		return ComplianceReport{}, err
	}
	query, err := countryQuery(country)
	if err != nil {
		return ComplianceReport{}, err
	}
	return get[ComplianceReport](ctx, c, "/v1/compliance-report", query, ComplianceReportMediaType, complianceReportSchema)
}

func get[T any](ctx context.Context, c *Client, path string, query url.Values, accept string, schema *responseSchema) (T, error) {
	var result T
	if err := c.do(ctx, http.MethodGet, path, query, nil, accept, schema, &result); err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}
