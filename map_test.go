package qortoo

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMapDistinguishesMissingEntriesAndNull(t *testing.T) {
	client, err := NewClient("go-binding-test", "map-json")
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())
	m, err := client.CreateMap("entries", nil)
	require.NoError(t, err)
	t.Cleanup(m.Close)

	require.Equal(t, TypeMap, m.Type())
	require.Zero(t, m.Len())
	dst, found, err := m.Get("")
	require.NoError(t, err)
	require.False(t, found)
	require.Zero(t, dst)

	previous, replaced, err := m.Put("", nil)
	require.NoError(t, err)
	require.False(t, replaced)
	require.Zero(t, previous)
	dst, found, err = m.Get("")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "null", dst.String())

	previous, replaced, err = m.Put("", json.Number("9007199254740993"))
	require.NoError(t, err)
	require.True(t, replaced)
	require.Equal(t, "null", previous.String())
	previous, found, err = m.Remove("")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "9007199254740993", previous.String())
	previous, found, err = m.Remove("")
	require.NoError(t, err)
	require.False(t, found)
	require.Zero(t, previous)

	_, _, err = m.Put("bad-key", make(chan int))
	require.Error(t, err)
	_, _, err = m.Put("\xff", "invalid UTF-8")
	require.Error(t, err)
	require.Zero(t, m.Len())
	m.Close()
	_, _, err = m.Get("")
	require.Error(t, err)
}

func TestMapTransactionAndSubscriptionPreserveEntryKeys(t *testing.T) {
	conn := NewLocalConnectivity()
	t.Cleanup(conn.Close)
	conn.SetRealtime(false)
	writer, err := NewClient("go-binding-test", "map-writer", WithLocalConnectivity(conn))
	require.NoError(t, err)
	t.Cleanup(writer.Close)
	require.NoError(t, writer.Open())
	reader, err := NewClient("go-binding-test", "map-reader", WithLocalConnectivity(conn))
	require.NoError(t, err)
	t.Cleanup(reader.Close)
	require.NoError(t, reader.Open())

	m, err := writer.SubscribeOrCreateMap("entries", nil)
	require.NoError(t, err)
	t.Cleanup(m.Close)
	const key = "日本\x00語"
	require.NoError(t, m.Transaction("write", func(tx *Map) error {
		_, _, err := tx.Put(key, "committed")
		return err
	}))
	var escaped *Map
	abort := errors.New("abort map changes")
	require.ErrorIs(t, m.TransactionContext(context.Background(), "abort", func(tx *Map) error {
		escaped = tx
		if _, _, err := tx.Remove(key); err != nil {
			return err
		}
		return abort
	}), abort)
	_, _, err = escaped.Get(key)
	require.Error(t, err)
	require.NoError(t, m.Sync())

	sub, err := reader.SubscribeMap("entries", nil)
	require.NoError(t, err)
	t.Cleanup(sub.Close)
	require.NoError(t, sub.Sync())
	var value string
	v, found, err := sub.Get(key)
	require.NoError(t, err)
	require.True(t, found)
	require.NoError(t, v.Decode(&value))
	require.Equal(t, "committed", value)
	require.Equal(t, 1, sub.Len())
}
