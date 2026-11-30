package qortoo

/*
#include <qortoo.h>
extern QortooMapTxCallback qortooGoMapTxCB(void);
*/
import "C"

import (
	"context"
	"encoding/json"
	"runtime"
	"unsafe"
)

// Map is a replicated collection of UTF-8 keys and JSON values. Concurrent
// changes to the same key resolve by logical timestamp. The empty string and
// strings containing embedded NUL are valid entry keys.
type Map struct {
	datatype
	ptr *C.QortooMap
}

func (c *Client) buildMap(
	key string,
	opts *DatatypeOptions,
	build func(*C.QortooClient, *C.char, *C.QortooDatatypeOptions, *C.QortooError) *C.QortooMap,
) (*Map, error) {
	var ptr *C.QortooMap
	err := buildDatatype(c, key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) {
		ptr = build(cl, k, o, e)
	})
	if err != nil {
		return nil, err
	}
	m := &Map{
		datatype: datatype{shared: C.qortoo_map_as_datatype(ptr), client: c},
		ptr:      ptr,
	}
	m.cleanup = runtime.AddCleanup(m, freeMapPtr, ptr)
	return m, nil
}

// CreateMap builds a writable map in StateCreating.
func (c *Client) CreateMap(key string, opts *DatatypeOptions) (*Map, error) {
	return c.buildMap(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooMap {
		return C.qortoo_map_create(cl, k, o, e)
	})
}

// SubscribeMap builds a map in StateSubscribing. Call Sync to load its state.
func (c *Client) SubscribeMap(key string, opts *DatatypeOptions) (*Map, error) {
	return c.buildMap(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooMap {
		return C.qortoo_map_subscribe(cl, k, o, e)
	})
}

// SubscribeOrCreateMap builds a writable map in StateSubscribingOrCreating.
func (c *Client) SubscribeOrCreateMap(key string, opts *DatatypeOptions) (*Map, error) {
	return c.buildMap(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooMap {
		return C.qortoo_map_subscribe_or_create(cl, k, o, e)
	})
}

// Put marshals value to JSON and stores it at key. replaced reports whether
// the entry existed. A previously stored JSON null returns (nil, true, nil).
// Numbers in previous are decoded as json.Number. A marshalling error leaves
// the map unchanged. A previous-value decoding error is returned after the write.
func (m *Map) Put(key string, value any) (previous any, replaced bool, err error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, false, err
	}
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_put_raw(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data))), C.uintptr_t(len(data)), &out, &cerr)
	return takeMapEntry(&out, &cerr)
}

// Get reads local state and decodes the value at key into dst. When the key
// exists, dst must be a non-nil pointer and found is true even if decoding fails.
// An absent key leaves dst unchanged and returns (false, nil). A stored JSON
// null is decoded using the same rules as encoding/json.
func (m *Map) Get(key string, dst any) (found bool, err error) {
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_get_raw(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)), &out, &cerr)
	raw := takeOwnedBytes(&out)
	if err := takeError(&cerr); err != nil || raw == nil {
		return false, err
	}
	return true, newJSONDecoder(raw).Decode(dst)
}

// Remove deletes a live entry and returns its prior value. found distinguishes
// an existing entry, including JSON null, from a missing key. As in Put,
// numbers are decoded as json.Number and decoding follows the native mutation.
func (m *Map) Remove(key string) (previous any, found bool, err error) {
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_remove_raw(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)), &out, &cerr)
	return takeMapEntry(&out, &cerr)
}

func takeMapEntry(out *C.QortooOwnedBytes, cerr *C.QortooError) (any, bool, error) {
	raw := takeOwnedBytes(out)
	if err := takeError(cerr); err != nil || raw == nil {
		return nil, false, err
	}
	value, err := decodeJSONValue(raw)
	return value, true, err
}

// Len returns the number of live entries in local state.
func (m *Map) Len() int {
	defer runtime.KeepAlive(m)
	return int(C.qortoo_map_len(m.ptr))
}

// Transaction executes fn atomically. Returning an error or panicking rolls
// back the changes made through tx. fn runs inline and tx is valid only during fn.
func (m *Map) Transaction(tag string, fn func(tx *Map) error) error {
	defer runtime.KeepAlive(m)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		C.qortoo_map_transaction(m.ptr, cTag, C.qortooGoMapTxCB(), userdata, cerr)
	})
}

// TransactionContext is Transaction continuing the trace of ctx.
// The callback runs inline and context cancellation does not interrupt it.
func (m *Map) TransactionContext(ctx context.Context, tag string, fn func(tx *Map) error) error {
	defer runtime.KeepAlive(m)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		withTraceContext(ctx, func(traceparent, tracestate *C.char) {
			C.qortoo_map_transaction_with_context(m.ptr, cTag, traceparent, tracestate, C.qortooGoMapTxCB(), userdata, cerr)
		})
	})
}

// Close releases the handle. The underlying map stays registered in its client.
// Transaction-scoped handles can be left to the enclosing callback. Close must
// not run concurrently with other methods on the same object.
func (m *Map) Close() {
	if m.release() {
		C.qortoo_map_free(m.ptr)
	}
	m.ptr = nil
}
