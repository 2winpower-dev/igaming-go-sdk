package igaming

import "encoding/json"

// CatalogEntry describes a provider or category record from the website catalog.
type CatalogEntry struct {
	ProviderID             string                 `json:"provider_id"`
	Name                   string                 `json:"name"`
	NameRU                 Nullable[string]       `json:"name_ru,omitzero"`
	EntryType              EntryType              `json:"entry_type"`
	WebsiteSlug            Nullable[string]       `json:"website_slug,omitzero"`
	SourceURL              string                 `json:"source_url"`
	ProfileURL             Nullable[string]       `json:"profile_url,omitzero"`
	ProfileURLRU           Nullable[string]       `json:"profile_url_ru,omitzero"`
	LogoURL                Nullable[string]       `json:"logo_url,omitzero"`
	CatalogCardPositionsEN []int64                `json:"catalog_card_positions_en"`
	CatalogCardPositionsRU []int64                `json:"catalog_card_positions_ru"`
	ListingCheckedAt       string                 `json:"listing_checked_at"`
	ProfileCheck           Nullable[ProfileCheck] `json:"profile_check,omitzero"`
}

// CatalogResponse describes the full website catalog and collection metadata.
type CatalogResponse struct {
	SchemaVersion  string                     `json:"schema_version"`
	GeneratedAt    string                     `json:"generated_at"`
	Publisher      Publisher                  `json:"publisher"`
	SourceCatalogs []string                   `json:"source_catalogs"`
	SourceSitemap  string                     `json:"source_sitemap"`
	Scope          string                     `json:"scope"`
	Coverage       map[string]json.RawMessage `json:"coverage"`
	DataPolicy     map[string]string          `json:"data_policy"`
	TotalEntries   int64                      `json:"total_entries"`
	Entries        []CatalogEntry             `json:"entries"`
}

// ComplianceReport describes an informational regulatory snapshot.
type ComplianceReport struct {
	SchemaVersion string             `json:"schema_version"`
	Jurisdiction  Jurisdiction       `json:"jurisdiction"`
	Regulators    Regulators         `json:"regulators"`
	Licensing     Licensing          `json:"licensing"`
	Taxation      Taxation           `json:"taxation"`
	Restrictions  Restrictions       `json:"restrictions"`
	Provenance    ReportProvenance   `json:"provenance"`
	Sources       []RegulatorySource `json:"sources"`
	Notice        string             `json:"notice"`
}

// Currency describes the local currency metadata.
type Currency struct {
	Code   string `json:"code"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

// GameItem describes metadata for a game in the sample.
type GameItem struct {
	GameID             string       `json:"game_id"`
	Title              string       `json:"title"`
	Slug               string       `json:"slug"`
	Provider           GameProvider `json:"provider"`
	Category           string       `json:"category"`
	Mechanics          string       `json:"mechanics"`
	GridLayout         string       `json:"grid_layout"`
	RTPDefaultPercent  float64      `json:"rtp_default_percent"`
	RTPRangesAvailable bool         `json:"rtp_ranges_available"`
	Volatility         string       `json:"volatility"`
	MaxWinMultiplier   int64        `json:"max_win_multiplier"`
	MinBetUSD          float64      `json:"min_bet_usd"`
	MaxBetUSD          float64      `json:"max_bet_usd"`
	ReleaseDate        string       `json:"release_date"`
	Features           []string     `json:"features"`
	Themes             []string     `json:"themes"`
	MobileOptimized    bool         `json:"mobile_optimized"`
}

// GameProvider describes the provider associated with a game.
type GameProvider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GameSearchResponse describes the matching games and the original query.
type GameSearchResponse struct {
	Query        string     `json:"query"`
	TotalResults int64      `json:"total_results"`
	Items        []GameItem `json:"items"`
}

// GeoResponse describes a country market profile.
type GeoResponse struct {
	CountryCode      string       `json:"country_code"`
	CountryName      string       `json:"country_name"`
	Region           string       `json:"region"`
	Tier             string       `json:"tier"`
	Currency         Currency     `json:"currency"`
	Timezones        []string     `json:"timezones"`
	UTCOffsetPrimary string       `json:"utc_offset_primary"`
	Regulation       Regulation   `json:"regulation"`
	Payments         Payments     `json:"payments"`
	Localization     Localization `json:"localization"`
	MarketingNotes   string       `json:"marketing_notes"`
}

// Jurisdiction describes the country and region covered by a report.
type Jurisdiction struct {
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	Region      string `json:"region"`
}

// Licensing describes the licensing information recorded in the GEO snapshot.
type Licensing struct {
	RecordedStatus        string `json:"recorded_status"`
	LocalLicenseAvailable bool   `json:"local_license_available"`
}

// Localization describes the recorded language and popular product categories.
type Localization struct {
	PrimaryLanguage  string   `json:"primary_language"`
	PopularVerticals []string `json:"popular_verticals"`
}

// Payments describes the recorded payment methods and restrictions.
type Payments struct {
	TopMethods         []string `json:"top_methods"`
	CryptoAllowed      bool     `json:"crypto_allowed"`
	CreditCardsAllowed bool     `json:"credit_cards_allowed"`
}

// ProfileCheck describes the outcome of a website profile link check.
type ProfileCheck struct {
	HTTPStatus Nullable[int64]  `json:"http_status,omitzero"`
	FinalURL   Nullable[string] `json:"final_url,omitzero"`
	CheckedAt  string           `json:"checked_at"`
}

// ProviderItem describes a website provider, brand or software system.
type ProviderItem struct {
	ProviderID             string                 `json:"provider_id"`
	Name                   string                 `json:"name"`
	NameRU                 Nullable[string]       `json:"name_ru,omitzero"`
	EntryType              EntryType              `json:"entry_type"`
	WebsiteSlug            Nullable[string]       `json:"website_slug,omitzero"`
	SourceURL              string                 `json:"source_url"`
	ProfileURL             Nullable[string]       `json:"profile_url,omitzero"`
	ProfileURLRU           Nullable[string]       `json:"profile_url_ru,omitzero"`
	LogoURL                Nullable[string]       `json:"logo_url,omitzero"`
	CatalogCardPositionsEN []int64                `json:"catalog_card_positions_en"`
	CatalogCardPositionsRU []int64                `json:"catalog_card_positions_ru"`
	ListingCheckedAt       string                 `json:"listing_checked_at"`
	ProfileCheck           Nullable[ProfileCheck] `json:"profile_check,omitzero"`
}

// ProviderListResponse describes the provider records returned by the website export.
type ProviderListResponse struct {
	TotalProviders int64          `json:"total_providers"`
	Providers      []ProviderItem `json:"providers"`
}

// Publisher describes the dataset publisher.
type Publisher struct {
	Name    string `json:"name"`
	Website string `json:"website"`
}

// Regulation describes the regulatory information recorded for a country.
type Regulation struct {
	Status                string  `json:"status"`
	LocalLicenseAvailable bool    `json:"local_license_available"`
	RegulatorName         string  `json:"regulator_name"`
	LegalGamblingAge      int64   `json:"legal_gambling_age"`
	TaxGGRPercent         float64 `json:"tax_ggr_percent"`
}

// Regulators describes the regulator information recorded in the snapshot.
type Regulators struct {
	RecordedName string `json:"recorded_name"`
}

// RegulatorySource describes a reference cited by a compliance report.
type RegulatorySource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ReportProvenance describes the origin and optional as-of date of the snapshot.
type ReportProvenance struct {
	Kind       string           `json:"kind"`
	ProfileURL string           `json:"profile_url"`
	DataAsOf   Nullable[string] `json:"data_as_of,omitzero"`
}

// Restrictions describes the recorded gambling age and payment restrictions.
type Restrictions struct {
	LegalGamblingAge   int64 `json:"legal_gambling_age"`
	CryptoAllowed      bool  `json:"crypto_allowed"`
	CreditCardsAllowed bool  `json:"credit_cards_allowed"`
}

// Taxation describes the reported tax rate and basis.
type Taxation struct {
	ReportedTaxGGRPercent Nullable[float64] `json:"reported_tax_ggr_percent,omitzero"`
	Basis                 Nullable[string]  `json:"basis,omitzero"`
}

// WageringCalculationResponse describes the server-calculated theoretical wagering results.
type WageringCalculationResponse struct {
	WageringType            WageringType `json:"wagering_type"`
	TotalTurnoverRequired   float64      `json:"total_turnover_required"`
	HouseEdgePercent        float64      `json:"house_edge_percent"`
	ExpectedTheoreticalGGR  float64      `json:"expected_theoretical_ggr"`
	PlayerExpectedValueEV   float64      `json:"player_expected_value_ev"`
	IsProfitableForOperator bool         `json:"is_profitable_for_operator"`
}

// WageringRequest describes the inputs to the wagering calculator.
type WageringRequest struct {
	DepositAmount      float64      `json:"deposit_amount"`
	BonusAmount        float64      `json:"bonus_amount"`
	WageringMultiplier float64      `json:"wagering_multiplier"`
	SlotRTPPercent     float64      `json:"slot_rtp_percent"`
	WageringType       WageringType `json:"wagering_type,omitempty"`
}
