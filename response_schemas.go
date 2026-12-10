package igaming

import "regexp"

// Success response rules from the bundled openapi.yaml snapshot.
var (
	stringSchema  = &responseSchema{kind: 's'}
	boolSchema    = &responseSchema{kind: 'b'}
	numberSchema  = &responseSchema{kind: 'n'}
	integerSchema = &responseSchema{kind: 'n', integer: true}
)

func arraySchema(items *responseSchema) *responseSchema {
	return &responseSchema{kind: '[', items: items}
}
func nullableSchema(schema *responseSchema) *responseSchema {
	copy := *schema
	copy.nullable = true
	return &copy
}

var catalogEntrySchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"provider_id":               stringSchema,
	"name":                      stringSchema,
	"name_ru":                   nullableSchema(stringSchema),
	"entry_type":                &responseSchema{kind: 's', values: []string{"provider_brand_or_software_system", "game_category"}},
	"website_slug":              nullableSchema(stringSchema),
	"source_url":                stringSchema,
	"profile_url":               nullableSchema(stringSchema),
	"profile_url_ru":            nullableSchema(stringSchema),
	"logo_url":                  nullableSchema(stringSchema),
	"catalog_card_positions_en": arraySchema(integerSchema),
	"catalog_card_positions_ru": arraySchema(integerSchema),
	"listing_checked_at":        stringSchema,
	"profile_check":             nullableSchema(profileCheckSchema),
}}

var catalogResponseSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"schema_version":  stringSchema,
	"generated_at":    stringSchema,
	"publisher":       publisherSchema,
	"source_catalogs": arraySchema(stringSchema),
	"source_sitemap":  stringSchema,
	"scope":           stringSchema,
	"coverage":        &responseSchema{kind: '{'},
	"data_policy":     &responseSchema{kind: '{', additional: stringSchema},
	"total_entries":   integerSchema,
	"entries":         arraySchema(catalogEntrySchema),
}}

var complianceReportSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"schema_version": &responseSchema{kind: 's', values: []string{"1.0"}},
	"jurisdiction":   jurisdictionSchema,
	"regulators":     regulatorsSchema,
	"licensing":      licensingSchema,
	"taxation":       taxationSchema,
	"restrictions":   restrictionsSchema,
	"provenance":     reportProvenanceSchema,
	"sources":        &responseSchema{kind: '[', items: regulatorySourceSchema, maxItems: 8},
	"notice":         &responseSchema{kind: 's', values: []string{"Informational reference snapshot. Regulatory information has not been independently verified and may be outdated. This report does not certify legal compliance or constitute legal advice."}},
}, closed: true}

var currencySchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"code":   stringSchema,
	"symbol": stringSchema,
	"name":   stringSchema,
}}

var gameItemSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"game_id":              stringSchema,
	"title":                stringSchema,
	"slug":                 stringSchema,
	"provider":             gameProviderSchema,
	"category":             stringSchema,
	"mechanics":            stringSchema,
	"grid_layout":          stringSchema,
	"rtp_default_percent":  numberSchema,
	"rtp_ranges_available": boolSchema,
	"volatility":           stringSchema,
	"max_win_multiplier":   integerSchema,
	"min_bet_usd":          numberSchema,
	"max_bet_usd":          numberSchema,
	"release_date":         stringSchema,
	"features":             arraySchema(stringSchema),
	"themes":               arraySchema(stringSchema),
	"mobile_optimized":     boolSchema,
}}

var gameProviderSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"id":   stringSchema,
	"name": stringSchema,
}}

var gameSearchResponseSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"query":         stringSchema,
	"total_results": integerSchema,
	"items":         arraySchema(gameItemSchema),
}}

var geoResponseSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"country_code":       stringSchema,
	"country_name":       stringSchema,
	"region":             stringSchema,
	"tier":               stringSchema,
	"currency":           currencySchema,
	"timezones":          arraySchema(stringSchema),
	"utc_offset_primary": stringSchema,
	"regulation":         regulationSchema,
	"payments":           paymentsSchema,
	"localization":       localizationSchema,
	"marketing_notes":    stringSchema,
}}

var jurisdictionSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"country_code": &responseSchema{kind: 's', minLength: 2, maxLength: 2, pattern: regexp.MustCompile("^[A-Z]{2}$")},
	"country_name": &responseSchema{kind: 's', minLength: 1, maxLength: 120},
	"region":       &responseSchema{kind: 's', minLength: 1, maxLength: 120},
}, closed: true}

var licensingSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"recorded_status":         &responseSchema{kind: 's', minLength: 1, maxLength: 120},
	"local_license_available": boolSchema,
}, closed: true}

var localizationSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"primary_language":  stringSchema,
	"popular_verticals": arraySchema(stringSchema),
}}

var paymentsSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"top_methods":          arraySchema(stringSchema),
	"crypto_allowed":       boolSchema,
	"credit_cards_allowed": boolSchema,
}}

var profileCheckSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"http_status": nullableSchema(integerSchema),
	"final_url":   nullableSchema(stringSchema),
	"checked_at":  stringSchema,
}}

var providerItemSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"provider_id":               stringSchema,
	"name":                      stringSchema,
	"name_ru":                   nullableSchema(stringSchema),
	"entry_type":                &responseSchema{kind: 's', values: []string{"provider_brand_or_software_system"}},
	"website_slug":              nullableSchema(stringSchema),
	"source_url":                stringSchema,
	"profile_url":               nullableSchema(stringSchema),
	"profile_url_ru":            nullableSchema(stringSchema),
	"logo_url":                  nullableSchema(stringSchema),
	"catalog_card_positions_en": arraySchema(integerSchema),
	"catalog_card_positions_ru": arraySchema(integerSchema),
	"listing_checked_at":        stringSchema,
	"profile_check":             nullableSchema(profileCheckSchema),
}}

var providerListResponseSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"total_providers": integerSchema,
	"providers":       arraySchema(providerItemSchema),
}}

var publisherSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"name":    stringSchema,
	"website": stringSchema,
}}

var regulationSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"status":                  stringSchema,
	"local_license_available": boolSchema,
	"regulator_name":          stringSchema,
	"legal_gambling_age":      integerSchema,
	"tax_ggr_percent":         numberSchema,
}}

var regulatorsSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"recorded_name": &responseSchema{kind: 's', minLength: 1, maxLength: 256},
}, closed: true}

var regulatorySourceSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"title": &responseSchema{kind: 's', minLength: 1, maxLength: 120},
	"url":   &responseSchema{kind: 's', maxLength: 512, pattern: regexp.MustCompile("^https://[^\\x09-\\x0d\\p{Z}\\x{FEFF}/?#]+[^\\x09-\\x0d\\p{Z}\\x{FEFF}]*$")},
}, closed: true}

var reportProvenanceSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"kind":        &responseSchema{kind: 's', values: []string{"reference_snapshot"}},
	"profile_url": &responseSchema{kind: 's', maxLength: 512, pattern: regexp.MustCompile("^https://[^\\x09-\\x0d\\p{Z}\\x{FEFF}/?#]+[^\\x09-\\x0d\\p{Z}\\x{FEFF}]*$")},
	"data_as_of":  &responseSchema{kind: 's', date: true, nullable: true},
}, closed: true}

var restrictionsSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"legal_gambling_age":   &responseSchema{kind: 'n', nonNegative: true, integer: true},
	"crypto_allowed":       boolSchema,
	"credit_cards_allowed": boolSchema,
}, closed: true}

var taxationSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"reported_tax_ggr_percent": &responseSchema{kind: 'n', nonNegative: true, nullable: true},
	"basis":                    &responseSchema{kind: 's', minLength: 1, maxLength: 120, nullable: true},
}, closed: true}

var wageringCalculationResponseSchema = &responseSchema{kind: '{', fields: map[string]*responseSchema{
	"wagering_type":              &responseSchema{kind: 's', values: []string{"bonus_only", "deposit_plus_bonus"}},
	"total_turnover_required":    numberSchema,
	"house_edge_percent":         numberSchema,
	"expected_theoretical_ggr":   numberSchema,
	"player_expected_value_ev":   numberSchema,
	"is_profitable_for_operator": boolSchema,
}}
