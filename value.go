package igaming

import (
	"bytes"
	"encoding/json"
)

// Nullable represents an omitted, null, or populated JSON field.
// Decode a complete snapshot into a fresh parent. Unmarshaling into an
// existing parent leaves omitted fields at their previous values.
type Nullable[T any] struct {
	value   T
	present bool
	valid   bool
}

// Present reports whether the field was present, including when it was null.
func (n Nullable[T]) Present() bool { return n.present }

// Value returns the decoded value and whether it was present and non-null.
func (n Nullable[T]) Value() (T, bool) { return n.value, n.valid }

// IsZero reports whether the field was omitted.
func (n Nullable[T]) IsZero() bool { return !n.present }

// MarshalJSON encodes the value, or null when there is no value.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if !n.valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.value)
}

// UnmarshalJSON decodes a present field and preserves explicit null.
func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	next := Nullable[T]{present: true}
	if !bytes.Equal(data, []byte("null")) {
		if err := json.Unmarshal(data, &next.value); err != nil {
			return err
		}
		next.valid = true
	}
	*n = next
	return nil
}

// EntryType identifies a website catalog entry classification.
type EntryType string

const (
	// EntryProvider identifies a provider, brand or software system.
	EntryProvider EntryType = "provider_brand_or_software_system"
	// EntryGameCategory identifies a game category.
	EntryGameCategory EntryType = "game_category"
)

// WageringType selects the base for the turnover calculation.
type WageringType string

const (
	// BonusOnly uses the bonus as the base and is the server default.
	BonusOnly WageringType = "bonus_only"
	// DepositPlusBonus uses the sum of the deposit and bonus as the base.
	DepositPlusBonus WageringType = "deposit_plus_bonus"
)
