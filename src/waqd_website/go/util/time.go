package util

import "time"

// NowTimestamp returns the current UTC time as an RFC 3339 string.
func NowTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
