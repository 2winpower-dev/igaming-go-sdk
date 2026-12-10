package igaming

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// responseSchema describes the subset of OpenAPI used by the six success
// responses. Its object fields are required. A nil schema permits any value.
type responseSchema struct {
	kind                 byte
	fields               map[string]*responseSchema
	additional           *responseSchema
	closed               bool
	items                *responseSchema
	maxItems             int
	nullable             bool
	integer              bool
	nonNegative          bool
	minLength, maxLength int
	values               []string
	pattern              *regexp.Regexp
	date                 bool
}

type responseValidator struct {
	*json.Decoder
	ctx    context.Context
	input  []byte
	output bytes.Buffer
	copied int
}

func validateResponse(ctx context.Context, data []byte, schema *responseSchema) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, newNetworkError(err)
	}
	// Valid checks syntax, the nesting limit, and the absence of trailing values
	// before the token walk inspects structure and checks object keys.
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, &ResponseValidationError{"expected one valid UTF-8 JSON document"}
	}
	if !validSurrogateEscapes(data) {
		return nil, &ResponseValidationError{"invalid Unicode surrogate escape"}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	validator := responseValidator{Decoder: decoder, ctx: ctx, input: data}
	reason := validator.value(schema)
	if err := ctx.Err(); err != nil {
		return nil, newNetworkError(err)
	}
	if reason != "" {
		return nil, &ResponseValidationError{reason}
	}
	if validator.copied == 0 {
		return data, nil
	}
	validator.output.Write(data[validator.copied:])
	return validator.output.Bytes(), nil
}

// The input has already passed json.Valid, so every backslash starts a
// complete escape inside a string, unless consumed by the preceding escape.
func validSurrogateEscapes(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if data[i] != 'u' {
			continue
		}
		unit, _ := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		i += 4
		switch {
		case unit >= 0xdc00 && unit <= 0xdfff:
			return false
		case unit >= 0xd800 && unit <= 0xdbff:
			if len(data)-i <= 6 || data[i+1] != '\\' || data[i+2] != 'u' {
				return false
			}
			low, _ := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

func (d *responseValidator) value(schema *responseSchema) string {
	if d.ctx.Err() != nil {
		return "validation canceled"
	}
	token, err := d.Token()
	if err != nil {
		return "invalid JSON token"
	}
	if token == nil {
		if schema == nil || schema.nullable {
			return ""
		}
		return "unexpected null"
	}
	kind := tokenKind(token)
	if schema != nil && kind != schema.kind {
		return "unexpected JSON type"
	}
	switch kind {
	case '{':
		return d.object(schema)
	case '[':
		count := 0
		var items *responseSchema
		if schema != nil {
			items = schema.items
		}
		for d.More() {
			count++
			if schema != nil && schema.maxItems > 0 && count > schema.maxItems {
				return "too many array items"
			}
			if reason := d.value(items); reason != "" {
				return reason
			}
		}
		return d.closingToken(']')
	}
	if schema == nil {
		return ""
	}
	switch v := token.(type) {
	case string:
		length := utf8.RuneCountInString(v)
		if length < schema.minLength || (schema.maxLength > 0 && length > schema.maxLength) {
			return "invalid string length"
		}
		if len(schema.values) != 0 && !slices.Contains(schema.values, v) {
			return "unexpected constant or enum value"
		}
		if schema.pattern != nil && !schema.pattern.MatchString(v) {
			return "string does not match response pattern"
		}
		if schema.date {
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return "invalid date"
			}
		}
	case json.Number:
		if schema.integer && !d.checkInteger(v.String()) {
			return "number is not an int64"
		}
		if schema.nonNegative && strings.HasPrefix(string(v), "-") {
			mantissa, _, _ := strings.Cut(strings.ToLower(string(v)), "e")
			if strings.ContainsAny(mantissa, "123456789") {
				return "number below minimum"
			}
		}
	}
	return ""
}

func tokenKind(token json.Token) byte {
	switch v := token.(type) {
	case json.Delim:
		return byte(v)
	case string:
		return 's'
	case bool:
		return 'b'
	case json.Number:
		return 'n'
	default:
		return 0
	}
}

func (d *responseValidator) object(schema *responseSchema) string {
	seen := make(map[string]struct{})
	required := 0
	start := int(d.InputOffset())
	keptField := false
	for d.More() {
		before := int(d.InputOffset())
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return "invalid object key"
		}
		if _, duplicate := seen[key]; duplicate {
			return "duplicate object key"
		}
		seen[key] = struct{}{}

		var field *responseSchema
		discard := false
		if schema != nil {
			if known, ok := schema.fields[key]; ok {
				field = known
				required++
			} else {
				if schema.closed {
					return "unknown field in closed object"
				}
				// Ignore aliases in the typed decode while still validating
				// their JSON values and checking the original keys for duplicates.
				for name := range schema.fields {
					if strings.EqualFold(key, name) {
						discard = true
						break
					}
				}
				field = schema.additional
			}
		}
		if !discard {
			if !keptField && before != start {
				// The first retained key follows a removed prefix. Drop its comma.
				end := int(d.InputOffset())
				keyStart := before + bytes.IndexByte(d.input[before:end], '"')
				d.replace(before, keyStart, "")
			}
			keptField = true
		}
		if reason := d.value(field); reason != "" {
			return reason
		}
		if discard {
			d.replace(before, int(d.InputOffset()), "")
		}
	}
	if schema != nil && required != len(schema.fields) {
		return "missing required object field"
	}
	return d.closingToken('}')
}

func (d *responseValidator) closingToken(want json.Delim) string {
	if token, err := d.Token(); err != nil || token != want {
		return "invalid container terminator"
	}
	return ""
}

func (d *responseValidator) checkInteger(text string) bool {
	if _, err := strconv.ParseInt(text, 10, 64); err == nil {
		return true
	}
	value, ok := integralDecimal(text)
	if !ok {
		return false
	}
	end := int(d.InputOffset())
	d.replace(end-len(text), end, value)
	return true
}

func (d *responseValidator) replace(start, end int, value string) {
	d.output.Write(d.input[d.copied:start])
	d.output.WriteString(value)
	d.copied = end
}

// JSON Schema permits decimal and exponent notation for integers. Convert
// these spellings exactly before encoding/json unmarshals them into int64.
func integralDecimal(text string) (string, bool) {
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(text), "e")
	magnitude, negative := strings.CutPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(magnitude, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0", true
	}
	power := 0
	if hasExponent {
		var err error
		power, err = strconv.Atoi(exponent)
		if err != nil || power < -len(text) || power > len(text)+19 {
			return "", false
		}
	}
	length := len(digits) + power - len(fraction)
	if length < 1 || length > 19 {
		return "", false
	}
	if length < len(digits) {
		if strings.Trim(digits[length:], "0") != "" {
			return "", false
		}
		digits = digits[:length]
	} else {
		digits += strings.Repeat("0", length-len(digits))
	}
	if negative {
		digits = "-" + digits
	}
	_, err := strconv.ParseInt(digits, 10, 64)
	return digits, err == nil
}
