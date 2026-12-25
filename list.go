package qortoo

/*
#include <qortoo.h>
extern QortooListTxCallback qortooGoListTxCB(void);
*/
import "C"

import (
	"bytes"
	"context"
	"runtime"
	"unsafe"
)

// List stores an ordered sequence of JSON values. Positions are zero-based.
type List struct {
	datatype
	ptr *C.QortooList
}

func (c *Client) buildList(
	key string,
	opts *DatatypeOptions,
	build func(*C.QortooClient, *C.char, *C.QortooDatatypeOptions, *C.QortooError) *C.QortooList,
) (*List, error) {
	var ptr *C.QortooList
	err := buildDatatype(c, key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) {
		ptr = build(cl, k, o, e)
	})
	if err != nil {
		return nil, err
	}
	l := &List{
		datatype: datatype{shared: C.qortoo_list_as_datatype(ptr), client: c},
		ptr:      ptr,
	}
	l.cleanup = runtime.AddCleanup(l, freeListPtr, ptr)
	return l, nil
}

// CreateList builds a writable list in StateCreating.
func (c *Client) CreateList(key string, opts *DatatypeOptions) (*List, error) {
	return c.buildList(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooList {
		return C.qortoo_list_create(cl, k, o, e)
	})
}

// SubscribeList builds a list in StateSubscribing. Call Sync to load its state.
func (c *Client) SubscribeList(key string, opts *DatatypeOptions) (*List, error) {
	return c.buildList(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooList {
		return C.qortoo_list_subscribe(cl, k, o, e)
	})
}

// SubscribeOrCreateList builds a writable list in StateSubscribingOrCreating.
func (c *Client) SubscribeOrCreateList(key string, opts *DatatypeOptions) (*List, error) {
	return c.buildList(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooList {
		return C.qortoo_list_subscribe_or_create(cl, k, o, e)
	})
}

// Len returns the number of live elements in local state.
func (l *List) Len() int {
	defer runtime.KeepAlive(l)
	return int(C.qortoo_list_len(l.ptr))
}

// Transaction executes fn atomically. Returning an error or panicking rolls
// back the changes made through tx. fn runs inline and tx is valid only during fn.
func (l *List) Transaction(tag string, fn func(tx *List) error) error {
	defer runtime.KeepAlive(l)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		C.qortoo_list_transaction(l.ptr, cTag, C.qortooGoListTxCB(), userdata, cerr)
	})
}

// TransactionContext is Transaction continuing the trace of ctx.
// The callback runs inline and context cancellation does not interrupt it.
func (l *List) TransactionContext(ctx context.Context, tag string, fn func(tx *List) error) error {
	defer runtime.KeepAlive(l)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		withTraceContext(ctx, func(traceparent, tracestate *C.char) {
			C.qortoo_list_transaction_with_context(l.ptr, cTag, traceparent, tracestate, C.qortooGoListTxCB(), userdata, cerr)
		})
	})
}

// Close releases the handle. The underlying list stays registered in its client.
// Transaction-scoped handles can be left to the enclosing callback. Close must
// not run concurrently with other methods on the same object.
func (l *List) Close() {
	if l.release() {
		C.qortoo_list_free(l.ptr)
	}
	l.ptr = nil
}

// Insert inserts one element before pos. Use Len() to append.
func (l *List) Insert(pos int, value any) error {
	data, err := encodeValue(value)
	if err != nil {
		return err
	}
	defer runtime.KeepAlive(l)
	var cerr C.QortooError
	C.qortoo_list_insert(l.ptr, C.uintptr_t(pos), bytePtr(data), C.uintptr_t(len(data)), &cerr)
	return takeError(&cerr)
}

// InsertMany inserts a nonempty sequence in one operation.
func (l *List) InsertMany(pos int, values []any) error {
	data, sizes, err := encodeBatch(values)
	if err != nil {
		return err
	}
	defer runtime.KeepAlive(l)
	var cerr C.QortooError
	C.qortoo_list_insert_many(l.ptr, C.uintptr_t(pos), bytePtr(data), C.uintptr_t(len(data)), unsafe.SliceData(sizes), C.uintptr_t(len(sizes)), &cerr)
	return takeError(&cerr)
}

// Get returns the element at pos.
func (l *List) Get(pos int) (Value, error) {
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_list_get(l.ptr, C.uintptr_t(pos), &out, &cerr)
	return takeValue(&out, &cerr)
}

// GetMany returns count consecutive elements starting at pos. Count must be positive.
func (l *List) GetMany(pos, count int) ([]Value, error) {
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBatch
	var cerr C.QortooError
	C.qortoo_list_get_many(l.ptr, C.uintptr_t(pos), C.uintptr_t(count), &out, &cerr)
	return takeBatch(&out, &cerr)
}

// Update replaces one element and returns its previous value.
func (l *List) Update(pos int, value any) (Value, error) {
	data, err := encodeValue(value)
	if err != nil {
		return Value{}, err
	}
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_list_update(l.ptr, C.uintptr_t(pos), bytePtr(data), C.uintptr_t(len(data)), &out, &cerr)
	return takeValue(&out, &cerr)
}

// UpdateMany replaces a nonempty range in one operation and returns its previous values.
func (l *List) UpdateMany(pos int, values []any) ([]Value, error) {
	data, sizes, err := encodeBatch(values)
	if err != nil {
		return nil, err
	}
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBatch
	var cerr C.QortooError
	C.qortoo_list_update_many(l.ptr, C.uintptr_t(pos), bytePtr(data), C.uintptr_t(len(data)), unsafe.SliceData(sizes), C.uintptr_t(len(sizes)), &out, &cerr)
	return takeBatch(&out, &cerr)
}

// Delete removes one element and returns its previous value.
func (l *List) Delete(pos int) (Value, error) {
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_list_delete(l.ptr, C.uintptr_t(pos), &out, &cerr)
	return takeValue(&out, &cerr)
}

// DeleteMany removes count consecutive elements and returns their previous values.
func (l *List) DeleteMany(pos, count int) ([]Value, error) {
	defer runtime.KeepAlive(l)
	var out C.QortooOwnedBatch
	var cerr C.QortooError
	C.qortoo_list_delete_many(l.ptr, C.uintptr_t(pos), C.uintptr_t(count), &out, &cerr)
	return takeBatch(&out, &cerr)
}

func encodeBatch(values []any) ([]byte, []C.uintptr_t, error) {
	data := []byte{}
	sizes := make([]C.uintptr_t, len(values))
	for i, v := range values {
		b, err := encodeValue(v)
		if err != nil {
			return nil, nil, err
		}
		data = append(data, b...)
		sizes[i] = C.uintptr_t(len(b))
	}
	return data, sizes, nil
}

func takeBatch(out *C.QortooOwnedBatch, cerr *C.QortooError) ([]Value, error) {
	defer C.qortoo_owned_batch_free(*out)
	if err := takeError(cerr); err != nil {
		return nil, err
	}
	data := unsafe.Slice((*byte)(out.bytes.data), out.bytes.len)
	sizes := unsafe.Slice(out.lengths, out.count)
	values := make([]Value, len(sizes))
	for i, n := range sizes {
		values[i] = Value{raw: bytes.Clone(data[:n])}
		data = data[n:]
	}
	return values, nil
}
