package common

import (
	"fmt"
	"reflect"
	"sync"
	"time"
)

var (
	timeType               = reflect.TypeOf(time.Time{})
	plainValueTypeCache    sync.Map // map[reflect.Type]bool
	immutableKeyTypeCache  sync.Map // map[reflect.Type]bool
)

type copyVisitKey struct {
	ptr uintptr
	typ reflect.Type
}

type sliceVisitKey struct {
	ptr    uintptr
	length int
	typ    reflect.Type
}

type copyState struct {
	rootKey      copyVisitKey
	rootDst      reflect.Value
	visited      map[copyVisitKey]reflect.Value
	activeSlices map[sliceVisitKey]reflect.Value
}

// DeepCopy returns a deep copy of src for relay request DTOs and JSON-like Go
// value graphs.
//
// Byte slices (including json.RawMessage) and slices of plain value types are
// copied via runtime bulk copy rather than element-by-element reflection,
// avoiding multi-second stalls on multi-megabyte request payloads.
//
// Scope and semantics:
//   - Exported struct fields, explicit zero values behind pointers, nil vs.
//     non-nil empty slices/maps, interface concrete values, time.Time values,
//     and pointer/map/slice reference cycles are preserved.
//   - Unexported struct fields (including unexported embedded structs and lazy
//     caches such as Message.parsedContent) are intentionally left at their zero
//     value so copied DTOs never alias mutable cache slices.
//   - Comparable map keys without pointer/interface references are reused by
//     value so keys with unexported fields preserve key identity.
//   - chan, func, and unsafe.Pointer fields are shallow-copied.
func DeepCopy[T any](src *T) (*T, error) {
	if src == nil {
		return nil, fmt.Errorf("copy source cannot be nil")
	}
	var dst T
	srcPtr := reflect.ValueOf(src)
	dstPtr := reflect.ValueOf(&dst)
	state := copyState{
		rootKey: copyVisitKey{ptr: srcPtr.Pointer(), typ: srcPtr.Type()},
		rootDst: dstPtr,
	}
	deepCopyValue(srcPtr.Elem(), dstPtr.Elem(), &state)
	return &dst, nil
}

func deepCopyValue(src, dst reflect.Value, state *copyState) {
	if !src.IsValid() {
		return
	}

	switch src.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128,
		reflect.String,
		reflect.Chan, reflect.Func, reflect.UnsafePointer:
		dst.Set(src)

	case reflect.Ptr:
		if src.IsNil() {
			return
		}
		key := copyVisitKey{ptr: src.Pointer(), typ: src.Type()}
		if key == state.rootKey {
			dst.Set(state.rootDst)
			return
		}
		if state.visited != nil {
			if prev, ok := state.visited[key]; ok {
				dst.Set(prev)
				return
			}
		} else {
			state.visited = make(map[copyVisitKey]reflect.Value)
		}
		cloned := reflect.New(src.Type().Elem())
		state.visited[key] = cloned
		deepCopyValue(src.Elem(), cloned.Elem(), state)
		dst.Set(cloned)

	case reflect.Interface:
		if src.IsNil() {
			return
		}
		elem := src.Elem()
		cloned := reflect.New(elem.Type()).Elem()
		deepCopyValue(elem, cloned, state)
		dst.Set(cloned)

	case reflect.Slice:
		if src.IsNil() {
			return
		}
		length := src.Len()
		elemType := src.Type().Elem()
		// Fast path for byte slices (including json.RawMessage) and slices of
		// plain immutable/primitive values: single runtime bulk copy.
		if elemType.Kind() == reflect.Uint8 || isPlainValueType(elemType) {
			cloned := reflect.MakeSlice(src.Type(), length, length)
			if length > 0 {
				reflect.Copy(cloned, src)
			}
			dst.Set(cloned)
			return
		}
		if length == 0 {
			dst.Set(reflect.MakeSlice(src.Type(), 0, 0))
			return
		}
		// Guard against self-referential slices (e.g. []any containing itself)
		// without aliasing independent non-cyclic slices that share backing storage.
		skey := sliceVisitKey{ptr: src.Pointer(), length: length, typ: src.Type()}
		if state.activeSlices != nil {
			if prev, ok := state.activeSlices[skey]; ok {
				dst.Set(prev)
				return
			}
		} else {
			state.activeSlices = make(map[sliceVisitKey]reflect.Value)
		}
		cloned := reflect.MakeSlice(src.Type(), length, length)
		state.activeSlices[skey] = cloned
		for i := 0; i < length; i++ {
			deepCopyValue(src.Index(i), cloned.Index(i), state)
		}
		delete(state.activeSlices, skey)
		dst.Set(cloned)

	case reflect.Array:
		if isPlainValueType(src.Type().Elem()) {
			dst.Set(src)
			return
		}
		for i := 0; i < src.Len(); i++ {
			deepCopyValue(src.Index(i), dst.Index(i), state)
		}

	case reflect.Map:
		if src.IsNil() {
			return
		}
		key := copyVisitKey{ptr: src.Pointer(), typ: src.Type()}
		if state.visited != nil {
			if prev, ok := state.visited[key]; ok {
				dst.Set(prev)
				return
			}
		} else {
			state.visited = make(map[copyVisitKey]reflect.Value)
		}
		cloned := reflect.MakeMapWithSize(src.Type(), src.Len())
		state.visited[key] = cloned
		immutableKey := isImmutableKeyType(src.Type().Key())
		plainVal := isPlainValueType(src.Type().Elem())
		iter := src.MapRange()
		for iter.Next() {
			k := iter.Key()
			if !immutableKey {
				clonedKey := reflect.New(k.Type()).Elem()
				deepCopyValue(k, clonedKey, state)
				k = clonedKey
			}
			v := iter.Value()
			if !plainVal {
				clonedVal := reflect.New(v.Type()).Elem()
				deepCopyValue(v, clonedVal, state)
				v = clonedVal
			}
			cloned.SetMapIndex(k, v)
		}
		dst.Set(cloned)

	case reflect.Struct:
		if isPlainValueType(src.Type()) {
			dst.Set(src)
			return
		}
		numField := src.NumField()
		for i := 0; i < numField; i++ {
			dstField := dst.Field(i)
			if !dstField.CanSet() {
				continue
			}
			deepCopyValue(src.Field(i), dstField, state)
		}
	}
}

// isPlainValueType reports whether values of type t can be safely copied by
// shallow assignment or reflect.Copy without aliasing mutable state or copying
// unexported struct fields (except time.Time, which is an immutable value type).
func isPlainValueType(t reflect.Type) bool {
	if cached, ok := plainValueTypeCache.Load(t); ok {
		return cached.(bool)
	}
	plain := computePlainValueType(t)
	plainValueTypeCache.Store(t, plain)
	return plain
}

func computePlainValueType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128,
		reflect.String:
		return true
	case reflect.Array:
		return isPlainValueType(t.Elem())
	case reflect.Struct:
		if t == timeType {
			return true
		}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() {
				return false
			}
			if !isPlainValueType(field.Type) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// isImmutableKeyType reports whether a comparable map key type contains only
// immutable values (including structs with unexported value fields) and no
// pointers or interfaces, so keys can be copied by value without zeroing
// unexported fields or aliasing mutable state.
func isImmutableKeyType(t reflect.Type) bool {
	if cached, ok := immutableKeyTypeCache.Load(t); ok {
		return cached.(bool)
	}
	immutable := computeImmutableKeyType(t)
	immutableKeyTypeCache.Store(t, immutable)
	return immutable
}

func computeImmutableKeyType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128,
		reflect.String:
		return true
	case reflect.Array:
		return isImmutableKeyType(t.Elem())
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if !isImmutableKeyType(t.Field(i).Type) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
