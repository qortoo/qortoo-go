package qortoo

/*
#include <qortoo.h>

// Fn-pointer getters defined in cgo.go's preamble (external linkage).
extern QortooOnStateChangeCallback qortooGoStateChangeCB(void);
extern QortooOnErrorCallback qortooGoErrorCB(void);
extern QortooUserdataDropCallback qortooGoUserdataDropCB(void);
extern QortooVariableTxCallback qortooGoVariableTxCB(void);
*/
import "C"

import (
	"context"
	"runtime"
)

// Variable is a last-writer-wins datatype holding a single JSON value.
//
// A variable always holds a value; before the first Set that value is JSON null,
// which is indistinguishable from an explicitly stored nil. Concurrent writes are
// resolved by the logical timestamp of each Set, so every replica converges on the
// same winner regardless of the order in which the writes arrive.
type Variable struct {
	datatype
	ptr *C.QortooVariable
}

func (c *Client) buildVariable(
	key string,
	opts *DatatypeOptions,
	build func(*C.QortooClient, *C.char, *C.QortooDatatypeOptions, *C.QortooError) *C.QortooVariable,
) (*Variable, error) {
	var ptr *C.QortooVariable
	err := buildDatatype(c, key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) {
		ptr = build(cl, k, o, e)
	})
	if err != nil {
		return nil, err
	}
	v := &Variable{
		datatype: datatype{shared: C.qortoo_variable_as_datatype(ptr), client: c},
		ptr:      ptr,
	}
	v.cleanup = runtime.AddCleanup(v, freeVariablePtr, ptr)
	return v, nil
}

// CreateVariable builds a variable in StateCreating (writable).
func (c *Client) CreateVariable(key string, opts *DatatypeOptions) (*Variable, error) {
	return c.buildVariable(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooVariable {
		return C.qortoo_variable_create(cl, k, o, e)
	})
}

// SubscribeVariable builds a variable in StateSubscribing (read-only until synced).
func (c *Client) SubscribeVariable(key string, opts *DatatypeOptions) (*Variable, error) {
	return c.buildVariable(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooVariable {
		return C.qortoo_variable_subscribe(cl, k, o, e)
	})
}

// SubscribeOrCreateVariable builds a variable in StateSubscribingOrCreating (writable).
func (c *Client) SubscribeOrCreateVariable(key string, opts *DatatypeOptions) (*Variable, error) {
	return c.buildVariable(key, opts, func(cl *C.QortooClient, k *C.char, o *C.QortooDatatypeOptions, e *C.QortooError) *C.QortooVariable {
		return C.qortoo_variable_subscribe_or_create(cl, k, o, e)
	})
}

// Set stores value and returns the previous JSON, initially null.
func (v *Variable) Set(value any) (Value, error) {
	data, err := encodeValue(value)
	if err != nil {
		return Value{}, err
	}
	defer runtime.KeepAlive(v)

	var previous C.QortooOwnedBytes
	var cerr C.QortooError
	// The native call copies data before returning, so passing Go memory is safe.
	C.qortoo_variable_set(
		v.ptr,
		bytePtr(data),
		C.uintptr_t(len(data)),
		&previous,
		&cerr,
	)
	return takeValue(&previous, &cerr)
}

// Get returns the local JSON without synchronizing or decoding it.
func (v *Variable) Get() (Value, error) {
	defer runtime.KeepAlive(v)
	var value C.QortooOwnedBytes
	var cerr C.QortooError
	C.qortoo_variable_get(v.ptr, &value, &cerr)
	return takeValue(&value, &cerr)
}

// Transaction executes fn atomically: if fn returns an error (or panics), every
// operation performed through tx is rolled back — restoring both the value and the
// timestamp the variable held before the transaction. fn runs inline on the calling
// goroutine; tx is only valid during the call. Use TransactionContext to keep the
// commit inside the trace of a calling span.
func (v *Variable) Transaction(tag string, fn func(tx *Variable) error) error {
	defer runtime.KeepAlive(v)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		C.qortoo_variable_transaction(v.ptr, cTag, C.qortooGoVariableTxCB(), userdata, cerr)
	})
}

// TransactionContext is Transaction continuing the trace of ctx: the commit and any
// sync it triggers become children of the span in ctx. Without a span in ctx it
// behaves exactly like Transaction. Cancellation of ctx is not honoured — fn runs
// inline on the calling goroutine.
func (v *Variable) TransactionContext(ctx context.Context, tag string, fn func(tx *Variable) error) error {
	defer runtime.KeepAlive(v)
	return runTransaction(tag, fn, func(cTag *C.char, userdata C.uintptr_t, cerr *C.QortooError) {
		withTraceContext(ctx, func(traceparent, tracestate *C.char) {
			C.qortoo_variable_transaction_with_context(
				v.ptr, cTag, traceparent, tracestate, C.qortooGoVariableTxCB(), userdata, cerr)
		})
	})
}

// Close releases this handle. The underlying datatype stays registered in its
// client. No-op for transaction-scoped handles. Close must not be called
// concurrently with other methods on the same object.
func (v *Variable) Close() {
	if v.release() {
		C.qortoo_variable_free(v.ptr)
	}
	v.ptr = nil
}
