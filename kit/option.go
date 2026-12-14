package kit

import "errors"

// Option distinguishes an absent value from a present zero value. Its zero value is None.
type Option[T any] struct {
	value   T
	present bool
}

// Some marks value as present, even if it is zero or nil.
func Some[T any](value T) Option[T] {
	return Option[T]{
		value:   value,
		present: true,
	}
}

// None returns an absent option.
func None[T any]() Option[T] { return Option[T]{} }

// TupleToOption keeps value only when ok is true.
func TupleToOption[T any](value T, ok bool) Option[T] {
	if !ok {
		return None[T]()
	}
	return Some(value)
}

// PointerToOption copies the pointed-to value, treating nil as absent.
func PointerToOption[T any](ptr *T) Option[T] {
	return Option[T]{
		value:   FromPtr(ptr),
		present: ptr != nil,
	}
}

// Get returns the value and whether it is present.
func (o Option[T]) Get() (T, bool) {
	return o.value, o.present
}

// IsPresent reports whether the option contains a value.
func (o Option[T]) IsPresent() bool {
	return o.present
}

// IsAbsent reports whether the option lacks a value.
func (o Option[T]) IsAbsent() bool {
	return !o.present
}

// MustGet returns the value or panics if absent.
func (o Option[T]) MustGet() T {
	if !o.present {
		panic(errors.New("no such element"))
	}
	return o.value
}

// OrElse returns the value or fallback if absent.
func (o Option[T]) OrElse(fallback T) T {
	if !o.present {
		return fallback
	}
	return o.value
}

// OrEmpty returns the value or T's zero value if absent.
func (o Option[T]) OrEmpty() T {
	return o.value
}

// ToPointer returns a pointer to a copy of the value, or nil if absent.
func (o Option[T]) ToPointer() *T {
	if !o.present {
		return nil
	}
	return new(o.value)
}
