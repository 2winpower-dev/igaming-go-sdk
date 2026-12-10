# 2WinPower iGaming Go SDK

The `igaming` package calls the public 2WinPower REST API for market profiles,
provider records, the website catalog, game search, theoretical wagering
calculations, and country compliance reports.

## Installation

The SDK has yet to be published. The minimum compatible toolchain is Go 1.25.0.
For production, use the latest patch of an [actively supported Go release].
Once the vanity module and version are published:

```sh
go get go.2wpower.com/igaming@v1.0.0
```

[actively supported Go release]: https://go.dev/doc/devel/release#policy

## Usage

```go
package main

import (
    "context"
    "fmt"
    "log"

    "go.2wpower.com/igaming"
)

func main() {
    if err := run(context.Background()); err != nil {
        log.Fatal(err)
    }
}

func run(ctx context.Context) error {
    client, err := igaming.NewClient(igaming.Config{})
    if err != nil {
        return err
    }
    defer client.CloseIdleConnections()

    geo, err := client.GetGeoProfile(ctx, "BR")
    if err != nil {
        return err
    }
    providers, err := client.ListProviders(ctx)
    if err != nil {
        return err
    }
    catalog, err := client.GetCatalog(ctx)
    if err != nil {
        return err
    }
    games, err := client.SearchGames(ctx, "Sweet Bonanza")
    if err != nil {
        return err
    }
    calculation, err := client.CalculateWagering(ctx, igaming.WageringRequest{
        DepositAmount:      100,
        BonusAmount:        100,
        WageringMultiplier: 35,
        SlotRTPPercent:     96.2,
        WageringType:       igaming.BonusOnly,
    })
    if err != nil {
        return err
    }
    report, err := client.GetComplianceReport(ctx, "BR")
    if err != nil {
        return err
    }

    fmt.Println(geo.CountryName, providers.TotalProviders, catalog.TotalEntries,
        games.TotalResults, calculation.TotalTurnoverRequired, report.SchemaVersion)
    return nil
}
```

Country codes are normalized to uppercase. An empty search returns all games.
Use the same currency for deposit and bonus amounts. An empty wagering type
selects the API default, `bonus_only`.
The amounts must be non-negative, with at least one positive amount. The
multiplier must be positive and the RTP must be in the interval (0, 100].
Wagering results are theoretical estimates. Verify the inputs, formulas, and
rounding independently before using them for exact financial calculations.

Create clients with `NewClient`. Request methods return a `ValidationError`
if the client is uninitialized or the context is nil. Calling
`CloseIdleConnections` on a nil or uninitialized client is safe.

Fields declared nullable in OpenAPI use `Nullable[T]`. `Present()` distinguishes
an omitted field from an explicit JSON null. `Value()` returns false for either
case and true for a populated field, including a numeric zero or empty string.
Timestamp and date fields retain the strings sent by the API. Catalog coverage
uses raw JSON values because its keys and value types are open-ended.
Decode a complete snapshot into a fresh parent struct. When decoding into an
existing struct, omitted fields retain their previous values.

Typed integers use signed `int64`, from −9,223,372,036,854,775,808 through
9,223,372,036,854,775,807. Integral decimal and exponent forms are accepted
within that range. Typed fractional numbers use IEEE 754 binary64
(`float64`). Decimal fractions can round, and tiny magnitudes can round to
zero. Values that overflow either type are rejected. Applications that require
exact monetary arithmetic must supply and verify their own decimal calculations.

## Error handling

```go
func classify(err error) string {
    var validation *igaming.ValidationError
    var api *igaming.APIError
    var network *igaming.NetworkError
    switch {
    case err == nil:
        return "success"
    case errors.Is(err, context.Canceled):
        return "canceled"
    case errors.Is(err, context.DeadlineExceeded):
        return "deadline exceeded"
    case errors.As(err, &validation):
        return "invalid input"
    case errors.Is(err, igaming.ErrResponseTooLarge):
        return "body exceeded the size limit"
    case errors.As(err, &api):
        return fmt.Sprintf("HTTP %d", api.StatusCode)
    case errors.Is(err, igaming.ErrContentType):
        return "unexpected media type"
    case errors.Is(err, igaming.ErrInvalidJSON):
        return "invalid JSON"
    case errors.As(err, &network):
        return "HTTP exchange failed"
    default:
        return "request failed"
    }
}
```

The error example also requires the standard library package `errors`.
API error messages include the HTTP status and omit server-provided body text.
An oversized HTTP error body still produces an `APIError` and also matches
`ErrResponseTooLarge`.
`ResponseValidationError` reports invalid JSON or a schema violation and
matches `ErrInvalidJSON`. A failed operation returns the zero value of its
response type. `NetworkError.Timeout()` identifies timeouts. The public error
chain excludes raw transport errors and server-supplied metadata.

## Transport and limits

- The default origin is `https://api.2wpower.com`. Set `Config.BaseURL` to use
  another HTTPS origin or a literal loopback IP over HTTP for local tests.
  Treat it as trusted application configuration.
- The default HTTP timeout is 10 seconds, including response reads. Set
  `Config.Timeout` to override it or use a context deadline for a specific call.
  The SDK checks cancellation after reading the body, during the validation
  walk, and before and after typed decoding. Individual parsing passes can
  finish before cancellation is observed. An observed cancellation returns a
  zero response and an error matching the context cause category via `errors.Is`.
- The client reuses HTTP/1.1 connections and verifies TLS certificates.
  Redirects, request retries, environment proxies and cookies are disabled.
- Per-response body limits are 2 MiB on success and 16 KiB for HTTP errors,
  measured after gzip decompression. The response header limit is 64 KiB.
  JSON is limited to 10,000 nested containers, including the root. Parsing
  buffers, key tracking and decoded Go values can together use more memory
  than the body limit. Applications control concurrent calls and should
  bound untrusted search input.
- Successful responses must have the documented media type and one UTF-8 JSON
  object matching the required fields, types and enum values in the contract.
  The client rejects duplicate decoded keys, malformed UTF-8 and unpaired
  UTF-16 surrogate escapes in both keys and values. Valid surrogate pairs and
  U+FFFD are accepted. Known fields bind by exact JSON name. Case variants
  follow the additional-property rules and cannot satisfy or overwrite a known
  field. Open typed objects ignore extensions, map-backed fields retain entries
  according to their schema, and closed Compliance Report objects reject extensions.

## Development contract check

The HTTP 200 schema check uses Python with the dependencies pinned in
`tools/requirements.txt`. With those dependencies available, set
`IGAMING_OPENAPI_CHECK=openapi.yaml` in the environment and run
`go test -run '^TestOpenAPIResponseSchemas$' -count=1 ./...`. CI runs this
check on the minimum Go toolchain.

## API contract

- [Public OpenAPI contract](https://api.2wpower.com/openapi.yaml)
- [Bundled OpenAPI snapshot](openapi.yaml)
- [Compliance Report standards](https://2wpower.com/standards)
- [Compliance Report schema](https://2wpower.com/standards/schema)

### Compliance Report technical specification

`GET /v1/compliance-report` requires one `country` query parameter containing two
ASCII letters. The server checks the raw query limit of 1024 bytes, country
syntax, coverage, and report availability before evaluating `Accept`.

Send `Accept: application/vnd.2wpower.compliance-report+json`. An HTTP 200
response uses the same media type and contains a `ComplianceReport` with schema
version `1.0`, jurisdiction, regulators, licensing, taxation, restrictions,
provenance, sources, and an informational notice. The tax rate, its basis, and
the provenance date can be null. The vendor media type has no IANA
registration, and a Private Enterprise Number (PEN) has yet to be assigned.

The endpoint can return 400 for invalid `Accept`, 404 for unavailable coverage,
406 for an unacceptable media type, 414 for an oversized query, 422 for an
invalid country parameter, or 503 when a report cannot be prepared. The
OpenAPI entry and its referenced schemas define the response details.

Regulatory information is an informational snapshot and may be outdated.
The Compliance Report provides no legal compliance certification.
Consult current official sources before making regulatory decisions.

## License

[MIT](LICENSE).
