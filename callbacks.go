package qortoo

// This file holds the //export trampolines invoked from Rust. cgo forbids
// definitions in the preamble of files containing //export, so the fn-pointer
// getters live in cgo.go.

/*
#include <qortoo.h>
*/
import "C"

import "runtime/cgo"

// handlerFromUserdata resolves the cgo.Handle passed through the uintptr_t
// userdata. Returns nil when userdata does not carry a *Handler.
func handlerFromUserdata(userdata uintptr) *Handler {
	if userdata == 0 {
		return nil
	}
	h, ok := cgo.Handle(userdata).Value().(*Handler)
	if !ok {
		return nil
	}
	return h
}

//export goQortooOnStateChange
func goQortooOnStateChange(userdata C.uintptr_t, oldState, newState C.int32_t) {
	// A Go panic must not unwind into the Rust worker thread.
	defer func() { _ = recover() }()
	if h := handlerFromUserdata(uintptr(userdata)); h != nil && h.OnStateChange != nil {
		h.OnStateChange(DatatypeState(oldState), DatatypeState(newState))
	}
}

//export goQortooOnError
func goQortooOnError(userdata C.uintptr_t, code C.int32_t, msg *C.char) {
	defer func() { _ = recover() }()
	if h := handlerFromUserdata(uintptr(userdata)); h != nil && h.OnError != nil {
		// msg is owned by Rust and only valid during this call: copy, don't free.
		h.OnError(&Error{Code: int32(code), Msg: C.GoString(msg)})
	}
}

//export goQortooUserdataDrop
func goQortooUserdataDrop(userdata C.uintptr_t) {
	if userdata != 0 {
		cgo.Handle(userdata).Delete()
		notifyLifecycle("handler_userdata")
	}
}

//export goQortooTxCallback
func goQortooTxCallback(txCounter *C.QortooCounter, userdata C.uintptr_t) C.int32_t {
	txc, ok := cgo.Handle(userdata).Value().(*txContext[Counter])
	if !ok {
		return 1
	}
	return txc.run(&Counter{
		datatype: datatype{shared: C.qortoo_counter_as_datatype(txCounter), borrowed: true},
		ptr:      txCounter,
	})
}

//export goQortooVariableTxCallback
func goQortooVariableTxCallback(txVariable *C.QortooVariable, userdata C.uintptr_t) C.int32_t {
	txc, ok := cgo.Handle(userdata).Value().(*txContext[Variable])
	if !ok {
		return 1
	}
	return txc.run(&Variable{
		datatype: datatype{shared: C.qortoo_variable_as_datatype(txVariable), borrowed: true},
		ptr:      txVariable,
	})
}

//export goQortooMapTxCallback
func goQortooMapTxCallback(txMap *C.QortooMap, userdata C.uintptr_t) C.int32_t {
	txc, ok := cgo.Handle(userdata).Value().(*txContext[Map])
	if !ok {
		return 1
	}
	tx := &Map{
		datatype: datatype{shared: C.qortoo_map_as_datatype(txMap), borrowed: true},
		ptr:      txMap,
	}
	defer tx.Close()
	return txc.run(tx)
}

//export goQortooListTxCallback
func goQortooListTxCallback(txList *C.QortooList, userdata C.uintptr_t) C.int32_t {
	txc, ok := cgo.Handle(userdata).Value().(*txContext[List])
	if !ok {
		return 1
	}
	tx := &List{
		datatype: datatype{shared: C.qortoo_list_as_datatype(txList), borrowed: true},
		ptr:      txList,
	}
	defer tx.Close()
	return txc.run(tx)
}
