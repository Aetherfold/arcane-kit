package kit

// NonZeroPtr returns nil for T's zero value and a pointer to a copy otherwise.
func NonZeroPtr[T comparable](value T) *T {
	var zero T
	if value == zero {
		return nil
	}
	return new(value)
}

// FromPtr returns the pointed-to value, or T's zero value if ptr is nil.
func FromPtr[T any](ptr *T) T {
	if ptr == nil {
		var zero T
		return zero
	}
	return *ptr
}
