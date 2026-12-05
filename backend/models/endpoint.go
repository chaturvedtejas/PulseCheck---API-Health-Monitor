package models

// Status constants for monitored endpoints.
const (
	StatusUP   = "UP"
	StatusDOWN = "DOWN"
)

// Endpoint represents a monitored API endpoint and its latest health check result.
type Endpoint struct {
	ID              string        `json:"id"`
	UserID          string        `json:"-"`
	Name            string        `json:"name"`
	URL             string        `json:"url"`
	Status          string        `json:"status"`
	StatusCode      *int          `json:"statusCode"`
	ResponseTime    *int64        `json:"responseTime"`
	LastChecked     *string       `json:"lastChecked"`
	Error           string        `json:"error"`
	IntervalSeconds int           `json:"intervalSeconds"`
	TimeoutSeconds  int           `json:"timeoutSeconds"`
	Retries         int           `json:"retries"`
	AlertWebhook    string        `json:"alertWebhook,omitempty"`
	AlertEmail      string        `json:"alertEmail,omitempty"`
	Uptime          float64       `json:"uptime"`
	History         []CheckRecord `json:"history"`
}

// CheckRecord represents one persisted health check.
type CheckRecord struct {
	ID           int64  `json:"id"`
	Status       string `json:"status"`
	StatusCode   *int   `json:"statusCode"`
	ResponseTime *int64 `json:"responseTime"`
	CheckedAt    string `json:"checkedAt"`
	Error        string `json:"error"`
}

// User is the public representation of an account.
type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	CreatedAt    string `json:"createdAt"`
	PasswordHash []byte `json:"-"`
}

// CreateEndpointRequest represents the payload to register a new endpoint.
type CreateEndpointRequest struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	IntervalSeconds int    `json:"intervalSeconds"`
	TimeoutSeconds  int    `json:"timeoutSeconds"`
	Retries         int    `json:"retries"`
	AlertWebhook    string `json:"alertWebhook"`
	AlertEmail      string `json:"alertEmail"`
}

// UpdateEndpointRequest contains the editable endpoint configuration.
type UpdateEndpointRequest struct {
	Name            string `json:"name"`
	IntervalSeconds int    `json:"intervalSeconds"`
	TimeoutSeconds  int    `json:"timeoutSeconds"`
	Retries         int    `json:"retries"`
	AlertWebhook    string `json:"alertWebhook"`
	AlertEmail      string `json:"alertEmail"`
}

// CheckResult represents the result written to the monitoring history.
type CheckResult struct {
	Status       string
	StatusCode   *int
	ResponseTime *int64
	LastChecked  string
	Error        string
}
