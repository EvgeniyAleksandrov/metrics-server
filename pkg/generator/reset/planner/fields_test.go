package planner

import (
	"strings"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/loader"
)

func TestGeneratedResetBasicSlicesAndMaps(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Count int
type Values []string

// generate:reset
type Sample struct {
	Number int
	Count Count
	Text string
	Enabled bool
	Ratio float64
	Values Values
	Lookup map[string]int
}
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	values := make(Values, 2, 5)
	lookup := map[string]int{"answer": 42}
	sample := Sample{
		Number: 10, Count: 20, Text: "text", Enabled: true, Ratio: 1.5,
		Values: values, Lookup: lookup,
	}
	sample.Reset()
	if sample.Number != 0 || sample.Count != 0 || sample.Text != "" || sample.Enabled || sample.Ratio != 0 {
		t.Fatalf("basic fields were not reset: %#v", sample)
	}
	if len(sample.Values) != 0 || cap(sample.Values) != 5 {
		t.Fatalf("slice len/cap = %d/%d, want 0/5", len(sample.Values), cap(sample.Values))
	}
	if len(sample.Lookup) != 0 {
		t.Fatalf("map was not cleared: %#v", sample.Lookup)
	}

	var nils Sample
	nils.Reset()
	var nilReceiver *Sample
	nilReceiver.Reset()
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}

func TestGeneratedResetArraysChannelsAndFunctions(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Buffer [2][]string
type Stream chan int

// generate:reset
type Sample struct {
	Buffer Buffer
	Matrix [2]map[string]int
	Stream Stream
	Input <-chan int
	Output chan<- string
	Callback func() error
}
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	stream := make(Stream)
	input := make(chan int)
	output := make(chan string)
	sample := Sample{
		Buffer: Buffer{[]string{"one"}, []string{"two"}},
		Matrix: [2]map[string]int{{"one": 1}, {"two": 2}},
		Stream: stream, Input: input, Output: output,
		Callback: func() error { return nil },
	}
	sample.Reset()
	if sample.Buffer[0] != nil || sample.Buffer[1] != nil {
		t.Fatalf("array was not zeroed: %#v", sample.Buffer)
	}
	if sample.Matrix[0] != nil || sample.Matrix[1] != nil {
		t.Fatalf("array maps were not zeroed: %#v", sample.Matrix)
	}
	if sample.Stream != nil || sample.Input != nil || sample.Output != nil || sample.Callback != nil {
		t.Fatalf("channels/function were not zeroed: %#v", sample)
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}

func TestGeneratedResetPointers(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Metadata struct{ Value int }

func (m *Metadata) Reset() { m.Value = 0 }

// generate:reset
type Sample struct {
	Count *int
	Text **string
	Values *[]int
	Metadata *Metadata
	Missing **string
}
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	count := 42
	text := "value"
	textPointer := &text
	values := make([]int, 2, 4)
	metadata := &Metadata{Value: 42}
	sample := Sample{
		Count: &count, Text: &textPointer, Values: &values, Metadata: metadata,
	}
	sample.Reset()
	if count != 0 || text != "" {
		t.Fatalf("pointed primitives = %d, %q", count, text)
	}
	if sample.Count != &count || sample.Text != &textPointer || sample.Values != &values || sample.Metadata != metadata {
		t.Fatal("non-nil pointers were replaced")
	}
	if len(values) != 0 || cap(values) != 4 {
		t.Fatalf("pointed slice len/cap = %d/%d, want 0/4", len(values), cap(values))
	}
	if metadata.Value != 0 {
		t.Fatalf("pointed struct was not reset: %#v", metadata)
	}
	if sample.Missing != nil {
		t.Fatal("nil pointer chain was allocated")
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}

func TestGeneratedResetNestedStructsAndImports(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"one/shared/shared.go": `package shared

type Value struct{ Number int }
`,
		"two/shared/shared.go": `package shared

type Value struct{ Text string }
`,
		"alpha/alpha.go": `package alpha

import (
	oneshared "fixture/one/shared"
	twoshared "fixture/two/shared"
)

type PointerChild struct{ Value int }

func (c *PointerChild) Reset() { c.Value = 0 }

type ValueChild struct{ Value int }

var valueResetCalled bool

func (ValueChild) Reset() { valueResetCalled = true }

type Plain struct{ Labels map[string]string }

// generate:reset
type Sample struct {
	First oneshared.Value
	Second twoshared.Value
	Pointer PointerChild
	Value ValueChild
	Plain Plain
	Child *Sample
}
`,
		"alpha/alpha_test.go": `package alpha

import (
	"testing"
	oneshared "fixture/one/shared"
	twoshared "fixture/two/shared"
)

func TestReset(t *testing.T) {
	valueResetCalled = false
	sample := Sample{
		First: oneshared.Value{Number: 42},
		Second: twoshared.Value{Text: "text"},
		Pointer: PointerChild{Value: 42},
		Value: ValueChild{Value: 42},
		Plain: Plain{Labels: map[string]string{"key": "value"}},
		Child: &Sample{Pointer: PointerChild{Value: 42}},
	}
	sample.Reset()
	if sample.First.Number != 0 || sample.Second.Text != "" {
		t.Fatalf("imported structs were not zeroed: %#v, %#v", sample.First, sample.Second)
	}
	if sample.Pointer.Value != 0 || !valueResetCalled {
		t.Fatalf("nested Reset methods were not called: %#v, %v", sample.Pointer, valueResetCalled)
	}
	if sample.Plain.Labels != nil {
		t.Fatalf("plain struct was not zeroed: %#v", sample.Plain)
	}
	if sample.Child == nil || sample.Child.Pointer.Value != 0 {
		t.Fatalf("marked child was not reset recursively: %#v", sample.Child)
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	content := string(plan.Files[0].Content)
	for _, fragment := range []string{"\"fixture/one/shared\"", "\"fixture/two/shared\"", "shared2.Value{}"} {
		if !strings.Contains(content, fragment) {
			t.Errorf("generated file does not contain %q:\n%s", fragment, content)
		}
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}

func TestGeneratedResetInterfaces(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Child struct{ Value int }

func (c *Child) Reset() { c.Value = 0 }

type Resettable interface{ Reset() }

// generate:reset
type Sample struct {
	Any any
	Typed Resettable
	Empty any
	Nil any
	AnyPointer *any
}
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	anyChild := &Child{Value: 1}
	typedChild := &Child{Value: 2}
	pointedChild := &Child{Value: 3}
	var pointed any = pointedChild
	sample := Sample{
		Any: anyChild, Typed: typedChild, Empty: "value", AnyPointer: &pointed,
	}
	sample.Reset()
	if anyChild.Value != 0 || typedChild.Value != 0 || pointedChild.Value != 0 {
		t.Fatalf("dynamic Reset was not called: %d, %d, %d", anyChild.Value, typedChild.Value, pointedChild.Value)
	}
	if sample.Empty != nil || sample.Nil != nil {
		t.Fatalf("interfaces were not nilled: %#v", sample)
	}
	if sample.AnyPointer != &pointed {
		t.Fatal("pointer to interface was replaced")
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}

func TestGeneratedResetGenerics(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

// generate:reset
type Box[T any] struct {
	Value T
	Values []T
}

// generate:reset
type Pair[K comparable, V any] struct {
	Key K
	Value V
	Items map[K]V
}

// generate:reset
type Odd[rs any] struct{ Value rs }
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	intBox := Box[int]{Value: 42, Values: make([]int, 2, 3)}
	intBox.Reset()
	if intBox.Value != 0 || len(intBox.Values) != 0 || cap(intBox.Values) != 3 {
		t.Fatalf("int box = %#v", intBox)
	}

	stringBox := Box[string]{Value: "value"}
	stringBox.Reset()
	if stringBox.Value != "" || len(stringBox.Values) != 0 || cap(stringBox.Values) != 0 {
		t.Fatalf("string box = %#v", stringBox)
	}

	pair := Pair[string, int]{Key: "key", Value: 42, Items: map[string]int{"key": 42}}
	pair.Reset()
	if pair.Key != "" || pair.Value != 0 || len(pair.Items) != 0 {
		t.Fatalf("pair = %#v", pair)
	}

	odd := Odd[int]{Value: 42}
	odd.Reset()
	if odd.Value != 0 {
		t.Fatalf("odd = %#v", odd)
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	content := string(plan.Files[0].Content)
	for _, fragment := range []string{"*Box[T]", "*Pair[K, V]", "func (rs2 *Odd[rs]) Reset()"} {
		if !strings.Contains(content, fragment) {
			t.Errorf("generated file does not contain %q:\n%s", fragment, content)
		}
	}
	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}
