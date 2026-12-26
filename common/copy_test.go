package common

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type copyTestNested struct {
	Label string
	Raw   json.RawMessage
	Tags  []string
}

type copyTestStruct struct {
	Model          string
	Stream         *bool
	Temperature    *float64
	MaxTokens      *uint
	NilPtr         *int
	Input          json.RawMessage
	RawBytes       []byte
	NilBytes       []byte
	EmptyBytes     []byte
	NilMap         map[string]any
	EmptyMap       map[string]any
	Extra          map[string]any
	AnyPayload     any
	TypedNilAny    any
	Nested         *copyTestNested
	Items          []copyTestNested
	FixedArr       [2]*int
	PlainArr       [3]int
	CreatedAt      time.Time
	SharedSliceA   []copyTestNested
	SharedSliceB   []copyTestNested
	unexportedText string
}

func TestDeepCopyNilSourceReturnsError(t *testing.T) {
	var src *copyTestStruct
	dst, err := DeepCopy(src)
	require.Error(t, err)
	assert.Nil(t, dst)
}

func TestDeepCopyPreservesSemanticsAndIsolatesMutations(t *testing.T) {
	falseVal := false
	zeroFloat := 0.0
	zeroUint := uint(0)
	arrZero := 0
	arrSeven := 7
	now := time.Date(2026, 12, 26, 15, 14, 18, 123456789, time.UTC)

	sharedBacking := []copyTestNested{
		{Label: "a", Raw: json.RawMessage(`{"x":1}`), Tags: []string{"t1"}},
		{Label: "b", Raw: json.RawMessage(`{"y":2}`), Tags: []string{"t2"}},
	}
	var typedNil *copyTestNested

	src := &copyTestStruct{
		Model:       "gpt-6.3-astra",
		Stream:      &falseVal,
		Temperature: &zeroFloat,
		MaxTokens:   &zeroUint,
		NilPtr:      nil,
		Input:       json.RawMessage(`[{"role":"user","content":"hello"}]`),
		RawBytes:    []byte("binary-data"),
		NilBytes:    nil,
		EmptyBytes:  []byte{},
		NilMap:      nil,
		EmptyMap:    map[string]any{},
		Extra: map[string]any{
			"nested": map[string]any{
				"list": []any{"one", json.RawMessage(`{"k":"v"}`)},
			},
			"flag": false,
		},
		AnyPayload:     []any{map[string]any{"role": "assistant"}, []byte("abc")},
		TypedNilAny:    typedNil,
		Nested:         &copyTestNested{Label: "nested", Raw: json.RawMessage(`"raw"`), Tags: []string{"alpha", "beta"}},
		Items:          []copyTestNested{{Label: "item-1", Raw: json.RawMessage(`1`), Tags: []string{"x"}}},
		FixedArr:       [2]*int{&arrZero, &arrSeven},
		PlainArr:       [3]int{1, 2, 3},
		CreatedAt:      now,
		SharedSliceA:   sharedBacking[:1],
		SharedSliceB:   sharedBacking[:2],
		unexportedText: "cached-value-must-not-be-copied",
	}

	dst, err := DeepCopy(src)
	require.NoError(t, err)
	require.NotNil(t, dst)
	require.NotSame(t, src, dst)

	// Explicit zero values behind pointers must stay non-nil and isolated.
	require.NotNil(t, dst.Stream)
	assert.False(t, *dst.Stream)
	assert.NotSame(t, src.Stream, dst.Stream)
	*dst.Stream = true
	assert.False(t, *src.Stream)

	require.NotNil(t, dst.Temperature)
	assert.Equal(t, 0.0, *dst.Temperature)
	assert.NotSame(t, src.Temperature, dst.Temperature)

	require.NotNil(t, dst.MaxTokens)
	assert.Equal(t, uint(0), *dst.MaxTokens)
	assert.NotSame(t, src.MaxTokens, dst.MaxTokens)
	assert.Nil(t, dst.NilPtr)

	// Byte slices and json.RawMessage are cloned, not aliased.
	assert.Equal(t, src.Input, dst.Input)
	dst.Input[0] = 'X'
	assert.Equal(t, byte('['), src.Input[0])

	assert.Equal(t, src.RawBytes, dst.RawBytes)
	dst.RawBytes[0] = 'Z'
	assert.Equal(t, byte('b'), src.RawBytes[0])

	// nil vs non-nil empty slices and maps are preserved.
	assert.Nil(t, dst.NilBytes)
	assert.NotNil(t, dst.EmptyBytes)
	assert.Empty(t, dst.EmptyBytes)
	assert.Nil(t, dst.NilMap)
	assert.NotNil(t, dst.EmptyMap)
	assert.Empty(t, dst.EmptyMap)

	// Nested interface/map/slice values are deep-copied.
	dstNestedMap := dst.Extra["nested"].(map[string]any)
	dstList := dstNestedMap["list"].([]any)
	dstRawInList := dstList[1].(json.RawMessage)
	dstRawInList[0] = '!'
	srcRawInList := src.Extra["nested"].(map[string]any)["list"].([]any)[1].(json.RawMessage)
	assert.Equal(t, byte('{'), srcRawInList[0])

	dstAnySlice := dst.AnyPayload.([]any)
	dstAnySlice[0].(map[string]any)["role"] = "mutated"
	assert.Equal(t, "assistant", src.AnyPayload.([]any)[0].(map[string]any)["role"])

	// Typed nil inside interface is preserved.
	dstTypedNil, ok := dst.TypedNilAny.(*copyTestNested)
	assert.True(t, ok)
	assert.Nil(t, dstTypedNil)

	// Arrays, plain arrays, time.Time, and unexported fields.
	require.NotNil(t, dst.FixedArr[0])
	assert.NotSame(t, src.FixedArr[0], dst.FixedArr[0])
	assert.Equal(t, 0, *dst.FixedArr[0])
	assert.Equal(t, 7, *dst.FixedArr[1])
	assert.Equal(t, [3]int{1, 2, 3}, dst.PlainArr)
	assert.True(t, dst.CreatedAt.Equal(now))
	assert.Empty(t, dst.unexportedText)

	// Independent non-cyclic slices sharing a backing array do not alias after copy.
	dst.SharedSliceA[0].Label = "mutated-a"
	assert.Equal(t, "a", dst.SharedSliceB[0].Label)
	assert.Equal(t, "a", src.SharedSliceA[0].Label)
}

func TestDeepCopyHandlesReferenceCycles(t *testing.T) {
	type cyclicNode struct {
		Name  string
		Next  *cyclicNode
		Self  map[string]any
		Slice []any
	}

	node := &cyclicNode{Name: "root"}
	node.Next = node
	node.Self = map[string]any{}
	node.Self["loop"] = node.Self
	node.Slice = make([]any, 1)
	node.Slice[0] = node.Slice

	cloned, err := DeepCopy(node)
	require.NoError(t, err)
	require.NotNil(t, cloned)
	assert.NotSame(t, node, cloned)
	assert.Same(t, cloned, cloned.Next)
	assert.Equal(t, "root", cloned.Name)

	// Mutating via the cyclic map reference affects cloned.Self, not node.Self.
	loopMap, ok := cloned.Self["loop"].(map[string]any)
	require.True(t, ok)
	loopMap["added"] = "cloned-only"
	assert.Equal(t, "cloned-only", cloned.Self["added"])
	_, leakedToSrc := node.Self["added"]
	assert.False(t, leakedToSrc)

	// Mutating via the cyclic slice reference affects cloned.Slice, not node.Slice.
	require.Len(t, cloned.Slice, 1)
	loopSlice, ok := cloned.Slice[0].([]any)
	require.True(t, ok)
	require.Len(t, loopSlice, 1)
	loopSlice[0] = "mutated-in-clone"
	assert.Equal(t, "mutated-in-clone", cloned.Slice[0])
	_, srcStillCyclic := node.Slice[0].([]any)
	assert.True(t, srcStillCyclic)
}

func TestDeepCopyPreservesUnexportedStructMapKeys(t *testing.T) {
	type privateKey struct {
		id int
	}
	type container struct {
		Values map[privateKey]string
	}
	src := &container{
		Values: map[privateKey]string{
			{id: 1}: "one",
			{id: 2}: "two",
		},
	}
	dst, err := DeepCopy(src)
	require.NoError(t, err)
	require.Len(t, dst.Values, 2)
	assert.Equal(t, "one", dst.Values[privateKey{id: 1}])
	assert.Equal(t, "two", dst.Values[privateKey{id: 2}])
	dst.Values[privateKey{id: 3}] = "three"
	assert.Len(t, src.Values, 2)
}

func BenchmarkDeepCopyLargeRawMessage16MB(b *testing.B) {
	type largeReq struct {
		Model string
		Input json.RawMessage
	}
	src := &largeReq{
		Model: "gpt-6.3-astra",
		Input: bytes.Repeat([]byte("a"), 16<<20),
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst, err := DeepCopy(src)
		if err != nil || len(dst.Input) != len(src.Input) {
			b.Fatalf("unexpected result: err=%v", err)
		}
	}
}
