package util

// StrPtr returns a pointer to the given string.
func StrPtr(value string) *string {
	return &value
}

// Float64Ptr returns a pointer to the given float64.
func Float64Ptr(value float64) *float64 {
	return &value
}

// IntPtr returns a pointer to the given int.
func IntPtr(value int) *int {
	return &value
}

// BoolPtr returns a pointer to the given bool.
func BoolPtr(value bool) *bool {
	return &value
}
