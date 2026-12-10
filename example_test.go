package igaming_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"go.2wpower.com/igaming"
)

func ExampleClient() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType := "application/json"
		var response string
		switch r.URL.Path {
		case "/v1/geo":
			response = geoFixture
		case "/v1/providers":
			response = providerFixture
		case "/v1/catalog":
			response = catalogFixture
		case "/v1/games/search":
			response = searchFixture
		case "/v1/calculate/wagering":
			response = wageringFixture
		case "/v1/compliance-report":
			mediaType = igaming.ComplianceReportMediaType
			response = complianceFixture
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mediaType)
		fmt.Fprint(w, response)
	}))
	defer server.Close()

	client, err := igaming.NewClient(igaming.Config{BaseURL: server.URL})
	if err != nil {
		panic(err)
	}
	defer client.CloseIdleConnections()
	ctx := context.Background()

	geo, err := client.GetGeoProfile(ctx, "br")
	if err != nil {
		panic(err)
	}
	providers, err := client.ListProviders(ctx)
	if err != nil {
		panic(err)
	}
	catalog, err := client.GetCatalog(ctx)
	if err != nil {
		panic(err)
	}
	games, err := client.SearchGames(ctx, "Sweet Bonanza")
	if err != nil {
		panic(err)
	}
	wagering, err := client.CalculateWagering(ctx, igaming.WageringRequest{
		DepositAmount: 100, BonusAmount: 100, WageringMultiplier: 35,
		SlotRTPPercent: 96.2, WageringType: igaming.BonusOnly,
	})
	if err != nil {
		panic(err)
	}
	report, err := client.GetComplianceReport(ctx, "BR")
	if err != nil {
		panic(err)
	}

	fmt.Println(geo.CountryCode, providers.TotalProviders, catalog.TotalEntries,
		games.TotalResults, wagering.TotalTurnoverRequired, report.SchemaVersion)
	// Output: BR 1 1 1 3500 1.0
}
