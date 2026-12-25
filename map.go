package qortoo

/*
#include <qortoo.h>
extern QortooMapTxCallback qortooGoMapTxCB(void);
*/
import "C"

import (
	"context"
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

// Put stores value and returns the previous JSON. replaced includes stored nulls.
func (m *Map) Put(key string, value any) (previous Value, replaced bool, err error) {
	data, err := encodeValue(value)
	if err != nil {
		return Value{}, false, err
	}
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_put(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)),
		bytePtr(data), C.uintptr_t(len(data)), &out, &cerr)
	return takeMapEntry(&out, &cerr)
}

// Get returns local JSON and reports whether key exists, including stored nulls.
func (m *Map) Get(key string) (value Value, found bool, err error) {
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_get(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)), &out, &cerr)
	return takeMapEntry(&out, &cerr)
}

// Remove deletes key and returns its prior JSON when present.
func (m *Map) Remove(key string) (previous Value, found bool, err error) {
	defer runtime.KeepAlive(m)
	var out C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_map_remove(m.ptr, (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(key))), C.uintptr_t(len(key)), &out, &cerr)
	return takeMapEntry(&out, &cerr)
}

func takeMapEntry(out *C.QortooOwnedBytes, cerr *C.QortooError) (Value, bool, error) {
	value, err := takeValue(out, cerr)
	return value, value.raw != nil && err == nil, err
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
