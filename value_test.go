package qortoo

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestValuePreservesJSONAcrossDatatypes(t *testing.T) {
	v := newVariable(t, "raw", "raw")
	raw := JSON(`  {"n":9007199254740993, "s":"<"}  `)
	_, err := v.Set(raw)
	require.NoError(t, err)
	value, err := v.Get()
	require.NoError(t, err)
	b := value.Bytes()
	b[0] = '!'
	require.Equal(t, string(raw), value.String())
	var dynamic map[string]any
	require.NoError(t, value.Decode(&dynamic))
	require.Equal(t, json.Number("9007199254740993"), dynamic["n"])
	encoded, err := json.Marshal([]any{value, raw, Value{}})
	require.NoError(t, err)
	require.JSONEq(t, "["+string(raw)+","+string(raw)+",null]", string(encoded))
	m, err := v.client.CreateMap("raw-map", nil)
	require.NoError(t, err)
	t.Cleanup(m.Close)
	_, _, err = m.Put("k", value)
	require.NoError(t, err)
	previous, ok, err := m.Put("k", JSON(" 3 "))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, value, previous)
	var mismatch int
	require.Error(t, previous.Decode(&mismatch))
	current, ok, err := m.Get("k")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, " 3 ", current.String())
}
