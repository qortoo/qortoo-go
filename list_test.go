package qortoo

import (
	"context"

	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListEditsAndRawValues(t *testing.T) {
	client, err := NewClient("go-binding-test", "list")
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())
	list, err := client.CreateList("values", nil)
	require.NoError(t, err)
	t.Cleanup(list.Close)
	require.Equal(t, TypeList, list.Type())
	raw := JSON(" 1.00 ")
	require.NoError(t, list.InsertMany(0, []any{raw, nil, "end"}))
	raw[1] = '9'
	first, err := list.Get(0)
	require.NoError(t, err)
	require.Equal(t, " 1.00 ", first.String())
	require.NoError(t, list.Insert(1, first))
	old, err := list.Update(1, JSON(`{"a":1}`))
	require.NoError(t, err)
	require.Equal(t, first, old)
	batch, err := list.UpdateMany(1, []any{"<", first})
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, batch[0].String())
	require.Equal(t, "null", batch[1].String())
	snapshot, err := list.GetMany(0, 4)
	require.NoError(t, err)
	require.Equal(t, first, snapshot[2])
	deleted, err := list.Delete(3)
	require.NoError(t, err)
	require.Equal(t, `"end"`, deleted.String())
	removed, err := list.DeleteMany(0, 2)
	require.NoError(t, err)
	require.Equal(t, snapshot[:2], removed)
	require.Equal(t, 1, list.Len())
	list.Close()
	require.Equal(t, " 1.00 ", removed[0].String())
}

func TestListRejectsInvalidBatchesAtomically(t *testing.T) {
	client, err := NewClient("go-binding-test", "invalid-list")
	require.NoError(t, err)
	t.Cleanup(client.Close)
	require.NoError(t, client.Open())
	list, err := client.CreateList("values", nil)
	require.NoError(t, err)
	t.Cleanup(list.Close)
	require.NoError(t, list.InsertMany(0, []any{1, 2}))
	version := list.ClientVersion()
	invalid := &Error{Code: ErrCodeInvalidDatatypeArgument}
	require.ErrorIs(t, list.InsertMany(0, nil), invalid)
	require.ErrorIs(t, list.Insert(-1, 0), invalid)
	_, err = list.GetMany(0, -1)
	require.ErrorIs(t, err, invalid)
	require.Error(t, list.InsertMany(0, []any{1, make(chan int)}))
	_, err = list.UpdateMany(0, []any{1, make(chan int)})
	require.Error(t, err)
	_, err = list.Update(0, make(chan int))
	require.Error(t, err)
	require.Error(t, list.Insert(0, make(chan int)))
	for _, bad := range []JSON{nil, {}, JSON("1 2"), {0xff}} {
		_, err = list.UpdateMany(0, []any{3, bad})
		require.ErrorIs(t, err, &Error{Code: ErrCodeValueConversion})
	}
	require.Equal(t, version, list.ClientVersion())
	data, err := list.ToJSON()
	require.NoError(t, err)
	require.JSONEq(t, "[1,2]", string(data))
}

func TestListTransactionSubscriptionAndDestroy(t *testing.T) {
	conn := NewLocalConnectivity()
	t.Cleanup(conn.Close)
	conn.SetRealtime(false)
	open := func(alias string) *Client {
		c, err := NewClient("go-binding-test", alias, WithLocalConnectivity(conn))
		require.NoError(t, err)
		t.Cleanup(c.Close)
		require.NoError(t, c.Open())
		return c
	}
	l, err := open("writer").SubscribeOrCreateList("items", nil)
	require.NoError(t, err)
	t.Cleanup(l.Close)
	require.NoError(t, l.Transaction("seed", func(tx *List) error { return tx.InsertMany(0, []any{1, 2}) }))
	abort := errors.New("abort")
	var expired *List
	require.ErrorIs(t, l.TransactionContext(context.Background(), "rollback", func(tx *List) error {
		expired = tx
		if _, err := tx.DeleteMany(0, 2); err != nil {
			return err
		}
		return abort
	}), abort)
	_, err = expired.Get(0)
	require.Error(t, err)
	require.NoError(t, l.Sync())
	sub, err := open("reader").SubscribeList("items", nil)
	require.NoError(t, err)
	t.Cleanup(sub.Close)
	require.NoError(t, sub.Sync())
	data, err := sub.ToJSON()
	require.NoError(t, err)
	require.JSONEq(t, "[1,2]", string(data))
	require.NoError(t, l.Destroy())
	require.NoError(t, l.Sync())
	require.Equal(t, StateDisabled, l.State())
}
