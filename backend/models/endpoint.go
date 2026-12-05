package models

// Status constants for monitored endpoints.
const (
	StatusUP   = "UP"
	StatusDOWN = "DOWN"
)

// Endpoint represents a monitored API endpoint and its latest health check result.
type Endpoint struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	URL          string  `json:"url"`
	Status       string  `json:"status"`
	StatusCode   *int    `json:"statusCode"`
	ResponseTime *int64  `json:"responseTime"`
	LastChecked  *string `json:"lastChecked"`
	Error        string  `json:"error"`
}

// CreateEndpointRequest represents the payload to register a new endpoint.
type CreateEndpointRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
