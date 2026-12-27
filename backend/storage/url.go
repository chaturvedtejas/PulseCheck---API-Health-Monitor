package storage

import (
	"errors"
	"net/url"
	"strings"
)

var (
	// ErrNotFound is returned when an endpoint ID does not exist.
	ErrNotFound = errors.New("endpoint not found")
	// ErrDuplicateURL is returned when an endpoint with the same URL already exists.
	ErrDuplicateURL = errors.New("an endpoint with this URL is already registered")
)

// normalizeURL standardizes scheme and host casing for reliable duplicate detection.
func normalizeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "/" && parsed.RawQuery == "" && parsed.Fragment == "" {
		parsed.Path = ""
	}
	return parsed.String()
}
