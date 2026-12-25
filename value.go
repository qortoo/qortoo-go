package qortoo

import (
	"bytes"
	"encoding/json"
)

// JSON supplies a single pre-encoded JSON value. Pass it directly to a write
// to preserve its bytes, including whitespace. The native SDK validates it.
type JSON []byte

// MarshalJSON embeds JSON as a value when nested in ordinary Go objects.
func (j JSON) MarshalJSON() ([]byte, error) { return j, nil }

// Value holds a snapshot of one JSON value. Its zero value represents JSON null.
// It remains usable after the originating datatype closes.
type Value struct{ raw []byte }

func (v Value) data() []byte {
	if v.raw == nil {
		return []byte("null")
	}
	return v.raw
}

// Bytes returns an independent copy of the original JSON.
func (v Value) Bytes() []byte { return bytes.Clone(v.data()) }

// String returns the JSON text, including quotes around a JSON string.
func (v Value) String() string { return string(v.data()) }

// MarshalJSON implements json.Marshaler.
func (v Value) MarshalJSON() ([]byte, error) { return v.Bytes(), nil }

// Decode reads v into a non-nil pointer. Numbers decoded into any use json.Number.
func (v Value) Decode(dst any) error {
	dec := json.NewDecoder(bytes.NewReader(v.data()))
	dec.UseNumber()
	return dec.Decode(dst)
}

func encodeValue(input any) ([]byte, error) {
	switch v := input.(type) {
	case JSON:
		// Even an empty JSON input must reach the core as a non-null slice.
		if v == nil {
			return []byte{}, nil
		}
		return v, nil
	case Value:
		return v.data(), nil
	default:
		return json.Marshal(input)
	}
}
