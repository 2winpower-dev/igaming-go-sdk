package igaming

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Set IGAMING_OPENAPI_CHECK to a local OpenAPI file to run the development check.
func TestOpenAPIResponseSchemas(t *testing.T) {
	path := os.Getenv("IGAMING_OPENAPI_CHECK")
	if path == "" {
		t.Skip("set IGAMING_OPENAPI_CHECK and install the pinned development requirements")
	}
	cmd := exec.CommandContext(t.Context(), "python", "-B", "tools/response_contract.py", path)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("read OpenAPI: %v %s", err, cmdErrorStderr(err))
	}
	var want map[string]json.RawMessage
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		operation string
		schema    *responseSchema
		model     any
	}{
		{"GET /v1/geo " + jsonType, geoResponseSchema, GeoResponse{}},
		{"GET /v1/providers " + jsonType, providerListResponseSchema, ProviderListResponse{}},
		{"GET /v1/catalog " + jsonType, catalogResponseSchema, CatalogResponse{}},
		{"GET /v1/games/search " + jsonType, gameSearchResponseSchema, GameSearchResponse{}},
		{"POST /v1/calculate/wagering " + jsonType, wageringCalculationResponseSchema, WageringCalculationResponse{}},
		{"GET /v1/compliance-report " + ComplianceReportMediaType, complianceReportSchema, ComplianceReport{}},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			if _, ok := want[tc.operation]; !ok {
				t.Fatal("missing HTTP 200 operation in OpenAPI")
			}
			got := sdkContract(t, tc.schema, reflect.TypeOf(tc.model), tc.operation)
			var expected any
			if err := json.Unmarshal(want[tc.operation], &expected); err != nil {
				t.Fatal(err)
			}
			compareContract(t, tc.operation, got, expected)
		})
		delete(want, tc.operation)
	}
	for operation := range want {
		t.Errorf("unmapped OpenAPI response: %s", operation)
	}
}

func cmdErrorStderr(err error) []byte {
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.Stderr
	}
	return nil
}

func sdkContract(t *testing.T, s *responseSchema, model reflect.Type, path string) map[string]any {
	t.Helper()
	result := map[string]any{}
	nullable := model.PkgPath() == reflect.TypeFor[Nullable[string]]().PkgPath() && strings.HasPrefix(model.Name(), "Nullable[")
	if nullable != s.nullable {
		t.Fatalf("%s: model %s and SDK schema disagree on nullability", path, model)
	}
	if nullable {
		result["nullable"] = true
		value, _ := model.FieldByName("value")
		model = value.Type
	}
	switch s.kind {
	case 's':
		result["type"] = "string"
		requireModelKind(t, model, reflect.String, path)
	case 'b':
		result["type"] = "boolean"
		requireModelKind(t, model, reflect.Bool, path)
	case 'n':
		if s.integer {
			result["type"] = "integer"
			requireModelKind(t, model, reflect.Int64, path)
		} else {
			result["type"] = "number"
			requireModelKind(t, model, reflect.Float64, path)
		}
	case '[':
		result["type"] = "array"
		requireModelKind(t, model, reflect.Slice, path)
		result["items"] = sdkContract(t, s.items, model.Elem(), path+"[]")
	case '{':
		result["type"] = "object"
		fields := map[string]any{}
		required := make([]string, 0, len(s.fields))
		result["properties"] = fields
		result["additionalProperties"] = !s.closed
		if model.Kind() == reflect.Map {
			requireModelKind(t, model.Key(), reflect.String, path)
			if len(s.fields) != 0 || s.closed {
				t.Fatalf("%s: invalid map schema", path)
			}
			if s.additional != nil {
				result["additionalProperties"] = sdkContract(t, s.additional, model.Elem(), path+".*")
			} else if model.Elem() != reflect.TypeFor[json.RawMessage]() {
				t.Fatalf("%s: expected json.RawMessage map values", path)
			}
		} else {
			requireModelKind(t, model, reflect.Struct, path)
			if model.NumField() != len(s.fields) || s.additional != nil {
				t.Fatalf("%s: incompatible struct and schema fields", path)
			}
			for i := range model.NumField() {
				field := model.Field(i)
				name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
				child, ok := s.fields[name]
				if name == "" || !ok || field.Anonymous || !field.IsExported() || fields[name] != nil {
					t.Fatalf("%s: invalid JSON field %q on %s", path, name, field.Name)
				}
				wantOptions := ""
				if child.nullable {
					wantOptions = "omitzero"
				}
				if options != wantOptions {
					t.Fatalf("%s.%s: JSON tag options = %q, want %q", path, name, options, wantOptions)
				}
				required = append(required, name)
				fields[name] = sdkContract(t, child, field.Type, path+"."+name)
			}
		}
		slices.Sort(required)
		result["required"] = stringsAsValues(required)
	default:
		t.Fatalf("%s: unknown SDK schema kind %q", path, s.kind)
	}
	if s.minLength != 0 {
		result["minLength"] = float64(s.minLength)
	}
	if s.maxLength != 0 {
		result["maxLength"] = float64(s.maxLength)
	}
	if s.maxItems != 0 {
		result["maxItems"] = float64(s.maxItems)
	}
	if s.nonNegative {
		result["minimum"] = float64(0)
	}
	if s.date {
		result["format"] = "date"
	}
	if s.pattern != nil {
		pattern := s.pattern.String()
		// Translate the SDK's explicit ECMAScript whitespace set to JSON Schema's spelling.
		result["pattern"] = strings.ReplaceAll(pattern, `\x09-\x0d\p{Z}\x{FEFF}`, `\s`)
	}
	if len(s.values) != 0 {
		values := slices.Clone(s.values)
		slices.Sort(values)
		result["values"] = stringsAsValues(values)
	}
	return result
}

func requireModelKind(t *testing.T, model reflect.Type, kind reflect.Kind, path string) {
	t.Helper()
	if model.Kind() != kind {
		t.Fatalf("%s: model %s is not %s", path, model, kind)
	}
}

func stringsAsValues(values []string) []any {
	result := make([]any, len(values))
	for i, value := range values {
		result[i] = value
	}
	return result
}

func compareContract(t *testing.T, path string, got, want any) {
	t.Helper()
	gotFields, gotObject := got.(map[string]any)
	wantFields, wantObject := want.(map[string]any)
	if gotObject && wantObject {
		for key, actual := range gotFields {
			compareContract(t, path+"."+key, actual, wantFields[key])
		}
		for key, expected := range wantFields {
			if _, ok := gotFields[key]; !ok {
				t.Errorf("%s.%s: missing SDK constraint, OpenAPI has %v", path, key, expected)
			}
		}
	} else if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: SDK = %v, OpenAPI = %v", path, got, want)
	}
}
