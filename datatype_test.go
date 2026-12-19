package qortoo

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDatatypeDestroyThroughSharedHandle(t *testing.T) {
	conn := NewLocalConnectivity()
	t.Cleanup(conn.Close)
	conn.SetRealtime(false)
	client, err := NewClient("go-binding-test", "datatype-destroy", WithLocalConnectivity(conn))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())

	counter, err := client.CreateCounter("count", nil)
	require.NoError(t, err)
	t.Cleanup(counter.Close)
	require.NoError(t, counter.Sync())
	require.NoError(t, counter.Destroy())
	require.Equal(t, StateDestroying, counter.State())
	require.NoError(t, counter.Sync())
	require.Equal(t, StateDisabled, counter.State())
}

func TestDatatypeToJSONReadsLocalValue(t *testing.T) {
	conn := NewLocalConnectivity()
	t.Cleanup(conn.Close)
	conn.SetRealtime(false)
	client, err := NewClient("go-binding-test", "datatype-json", WithLocalConnectivity(conn))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())

	counter, err := client.CreateCounter("count", nil)
	require.NoError(t, err)
	t.Cleanup(counter.Close)
	variable, err := client.CreateVariable("value", nil)
	require.NoError(t, err)
	t.Cleanup(variable.Close)
	entries, err := client.CreateMap("entries", nil)
	require.NoError(t, err)
	t.Cleanup(entries.Close)

	checkJSON := func(value interface {
		ToJSON() (json.RawMessage, error)
	}, want string) {
		t.Helper()
		raw, err := value.ToJSON()
		require.NoError(t, err)
		require.Equal(t, want, string(raw))
	}
	checkJSON(counter, "0")
	checkJSON(variable, "null")
	checkJSON(entries, "{}")

	_, err = counter.IncreaseBy(math.MinInt64)
	require.NoError(t, err)
	checkJSON(counter, "-9223372036854775808")

	_, err = variable.Set(json.RawMessage(`{"id":9007199254740993}`))
	require.NoError(t, err)
	checkJSON(variable, `{"id":9007199254740993}`)

	_, _, err = entries.Put("null", nil)
	require.NoError(t, err)
	_, _, err = entries.Put("removed", 42)
	require.NoError(t, err)
	_, _, err = entries.Remove("removed")
	require.NoError(t, err)
	checkJSON(entries, `{"null":null}`)
	require.Equal(t, StateCreating, entries.State())
	require.Zero(t, entries.SyncedClientVersion())

	entries.Close()
	raw, err := entries.ToJSON()
	require.ErrorIs(t, err, &Error{Code: ErrCodeInvalidArgument})
	require.Nil(t, raw)
}

func TestDatatypeToJSONReadsTransactionValue(t *testing.T) {
	client, err := NewClient("go-binding-test", "transaction-json")
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())
	counter, err := client.CreateCounter("count", nil)
	require.NoError(t, err)
	t.Cleanup(counter.Close)

	var during json.RawMessage
	abort := errors.New("abort counter change")
	err = counter.Transaction("read", func(tx *Counter) error {
		if _, err := tx.IncreaseBy(42); err != nil {
			return err
		}
		var err error
		during, err = tx.ToJSON()
		if err != nil {
			return err
		}
		return abort
	})
	require.ErrorIs(t, err, abort)
	after, err := counter.ToJSON()
	require.NoError(t, err)
	require.Equal(t, "0", string(after))
	require.Equal(t, "42", string(during))
}
