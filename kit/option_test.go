package kit

import (
	"testing"
	"time"
)

func TestOption(t *testing.T) {
	var absent Option[bool]
	if absent != None[bool]() || PointerToOption[bool](nil) != absent || TupleToOption(true, false) != absent {
		t.Fatal("absent options must compare equal and discard the input")
	}
	if !absent.IsAbsent() || absent.IsPresent() || absent.ToPointer() != nil || !absent.OrElse(true) || absent.OrEmpty() {
		t.Fatal("absent option did not use the expected defaults")
	}

	value := false
	present := PointerToOption(&value)
	value = true
	if present != Some(false) || present == absent || present.OrElse(true) || present.MustGet() {
		t.Fatal("explicit false must be preserved independently of the input pointer")
	}
	ptr := present.ToPointer()
	if ptr == nil || *ptr {
		t.Fatal("expected a non-nil pointer to false")
	}
	if v, ok := TupleToOption([]int(nil), true).Get(); !ok || v != nil {
		t.Fatal("a nil slice can be present")
	}
}

func TestMustGetAbsent(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("MustGet on None did not panic")
		}
	}()
	None[int]().MustGet()
}

func TestNonZeroPtr(t *testing.T) {
	if NonZeroPtr("") != nil || NonZeroPtr(time.Time{}) != nil || FromPtr(NonZeroPtr("x")) != "x" {
		t.Fatal("only zero values should become nil")
	}
}
