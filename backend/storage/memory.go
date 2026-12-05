package storage

import (
	"errors"
	"net/url"
	"strings"
	"sync"

	"pulsecheck/backend/models"
)

var (
	// ErrNotFound is returned when an endpoint ID does not exist.
	ErrNotFound = errors.New("endpoint not found")
	// ErrDuplicateURL is returned when an endpoint with the same URL already exists.
	ErrDuplicateURL = errors.New("an endpoint with this URL is already registered")
)

// MemoryStore provides thread-safe in-memory storage for monitored endpoints.
type MemoryStore struct {
	mu        sync.RWMutex
	endpoints map[string]models.Endpoint
	order     []string
}

// NewMemoryStore initializes a new empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		endpoints: make(map[string]models.Endpoint),
		order:     make([]string, 0),
	}
}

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

// Add stores a new endpoint if its URL is not already registered.
func (s *MemoryStore) Add(ep models.Endpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	targetNorm := normalizeURL(ep.URL)
	for _, existing := range s.endpoints {
		if normalizeURL(existing.URL) == targetNorm {
			return ErrDuplicateURL
		}
	}

	s.endpoints[ep.ID] = ep
	s.order = append(s.order, ep.ID)
	return nil
}

// GetAll returns all endpoints in registration order.
func (s *MemoryStore) GetAll() []models.Endpoint {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]models.Endpoint, 0, len(s.order))
	for _, id := range s.order {
		if ep, ok := s.endpoints[id]; ok {
			result = append(result, ep)
		}
	}
	return result
}

// GetByID retrieves a single endpoint by ID.
func (s *MemoryStore) GetByID(id string) (models.Endpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ep, ok := s.endpoints[id]
	if !ok {
		return models.Endpoint{}, ErrNotFound
	}
	return ep, nil
}

// Update replaces an existing endpoint's stored data.
func (s *MemoryStore) Update(ep models.Endpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.endpoints[ep.ID]; !ok {
		return ErrNotFound
	}
	s.endpoints[ep.ID] = ep
	return nil
}

// Delete removes an endpoint by ID.
func (s *MemoryStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.endpoints[id]; !ok {
		return ErrNotFound
	}
	delete(s.endpoints, id)

	filtered := make([]string, 0, len(s.order)-1)
	for _, existingID := range s.order {
		if existingID != id {
			filtered = append(filtered, existingID)
		}
	}
	s.order = filtered
	return nil
}
