package pool

import (
	"sync"
	"testing"
)

type testObject struct {
	value  int
	resets int
}

func (o *testObject) Reset() {
	o.value = 0
	o.resets++
}

func TestGetCreatesValue(t *testing.T) {
	factoryCalls := 0
	pool := New(func() *testObject {
		factoryCalls++
		return &testObject{value: 42}
	})

	got := pool.Get()

	if got == nil {
		t.Fatal("Get() = nil, want new object")
	}
	if factoryCalls != 1 {
		t.Fatalf("factory calls = %d, want 1", factoryCalls)
	}
	if got.value != 42 {
		t.Fatalf("value = %d, want 42", got.value)
	}
	if got.resets != 0 {
		t.Fatalf("Reset() calls = %d, want 0", got.resets)
	}
}

func TestGetAfterPut(t *testing.T) {
	factoryCalls := 0
	pool := New(func() *testObject {
		factoryCalls++
		return &testObject{}
	})
	stored := &testObject{value: 42}
	pool.Put(stored)

	got := pool.Get()

	if got == nil {
		t.Fatal("Get() = nil, want object")
	}
	wantFactoryCalls := 1
	if got == stored {
		wantFactoryCalls = 0
	}
	if factoryCalls != wantFactoryCalls {
		t.Fatalf("factory calls = %d, want %d", factoryCalls, wantFactoryCalls)
	}
}

func TestPutResetsValueBeforeGet(t *testing.T) {
	pool := New(func() *testObject {
		return &testObject{}
	})
	stored := &testObject{value: 42}

	pool.Put(stored)

	if stored.value != 0 {
		t.Fatalf("value after Put() = %d, want 0", stored.value)
	}
	if stored.resets != 1 {
		t.Fatalf("Reset() calls after Put() = %d, want 1", stored.resets)
	}

	got := pool.Get()
	if got == nil {
		t.Fatal("Get() = nil, want object")
	}
	if got.value != 0 {
		t.Fatalf("value after Get() = %d, want 0", got.value)
	}
	wantResets := 0
	if got == stored {
		wantResets = 1
	}
	if got.resets != wantResets {
		t.Fatalf("Reset() calls after Get() = %d, want %d", got.resets, wantResets)
	}
}

func TestPoolWithResetterInterface(t *testing.T) {
	type resetter interface {
		Reset()
	}

	pool := New(func() resetter {
		return &testObject{}
	})
	stored := &testObject{value: 42}

	pool.Put(stored)
	got := pool.Get()

	object, ok := got.(*testObject)
	if !ok {
		t.Fatalf("Get() type = %T, want *testObject", got)
	}
	if object.value != 0 {
		t.Fatalf("value = %d, want 0", object.value)
	}
	wantResets := 0
	if object == stored {
		wantResets = 1
	}
	if object.resets != wantResets {
		t.Fatalf("Reset() calls = %d, want %d", object.resets, wantResets)
	}
}

func TestPutIgnoresNilPointer(t *testing.T) {
	factoryCalls := 0
	pool := New(func() *testObject {
		factoryCalls++
		return &testObject{}
	})
	var value *testObject

	pool.Put(value)
	got := pool.Get()

	if got == nil {
		t.Fatal("Get() after Put(nil) = nil, want factory object")
	}
	if factoryCalls != 1 {
		t.Fatalf("factory calls = %d, want 1", factoryCalls)
	}
}

func TestPoolConcurrent(t *testing.T) {
	pool := New(func() *testObject {
		return &testObject{}
	})

	var waitGroup sync.WaitGroup
	for range 50 {
		waitGroup.Go(func() {
			for i := range 100 {
				value := pool.Get()
				value.value = i
				pool.Put(value)
			}
		})
	}
	waitGroup.Wait()
}
