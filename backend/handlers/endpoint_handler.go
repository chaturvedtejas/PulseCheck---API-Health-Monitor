package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"pulsecheck/backend/models"
	"pulsecheck/backend/services"
	"pulsecheck/backend/storage"
)

// EndpointHandler handles REST API requests for endpoint monitoring.
type EndpointHandler struct {
	store   *storage.MemoryStore
	checker *services.HealthChecker
}

// NewEndpointHandler creates a new EndpointHandler.
func NewEndpointHandler(store *storage.MemoryStore, checker *services.HealthChecker) *EndpointHandler {
	return &EndpointHandler{
		store:   store,
		checker: checker,
	}
}

// HealthCheck handles GET /api/health.
func (h *EndpointHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "ok",
		"service":   "pulsecheck-backend",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

// ListEndpoints handles GET /api/endpoints.
func (h *EndpointHandler) ListEndpoints(c *gin.Context) {
	endpoints := h.store.GetAll()
	c.JSON(http.StatusOK, endpoints)
}

// CreateEndpoint handles POST /api/endpoints.
func (h *EndpointHandler) CreateEndpoint(c *gin.Context) {
	var req models.CreateEndpointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON request body"})
		return
	}

	name := strings.TrimSpace(req.Name)
	targetURL := strings.TrimSpace(req.URL)

	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API name is required"})
		return
	}
	if len(name) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API name must be 100 characters or fewer"})
		return
	}
	if targetURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API URL is required"})
		return
	}

	if err := services.ValidateTargetURL(c.Request.Context(), targetURL); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	id, err := generateID()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate endpoint ID"})
		return
	}

	ep := models.Endpoint{
		ID:     id,
		Name:   name,
		URL:    targetURL,
		Status: models.StatusDOWN,
	}

	if err := h.store.Add(ep); err != nil {
		if errors.Is(err, storage.ErrDuplicateURL) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save endpoint"})
		return
	}

	// Perform immediate initial health check.
	result := h.checker.Check(c.Request.Context(), ep.URL)
	ep.Status = result.Status
	ep.StatusCode = result.StatusCode
	ep.ResponseTime = result.ResponseTime
	lastChecked := result.LastChecked
	ep.LastChecked = &lastChecked
	ep.Error = result.Error

	_ = h.store.Update(ep)

	c.JSON(http.StatusCreated, ep)
}

// CheckEndpoint handles POST /api/endpoints/:id/check.
func (h *EndpointHandler) CheckEndpoint(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	ep, err := h.store.GetByID(id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Endpoint not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve endpoint"})
		return
	}

	result := h.checker.Check(c.Request.Context(), ep.URL)
	ep.Status = result.Status
	ep.StatusCode = result.StatusCode
	ep.ResponseTime = result.ResponseTime
	lastChecked := result.LastChecked
	ep.LastChecked = &lastChecked
	ep.Error = result.Error

	if err := h.store.Update(ep); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Endpoint was deleted during check"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update endpoint status"})
		return
	}

	c.JSON(http.StatusOK, ep)
}

// CheckAllEndpoints handles POST /api/endpoints/check-all.
func (h *EndpointHandler) CheckAllEndpoints(c *gin.Context) {
	endpoints := h.store.GetAll()
	if len(endpoints) == 0 {
		c.JSON(http.StatusOK, []models.Endpoint{})
		return
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 10) // Bound concurrent outbound checks

	for _, ep := range endpoints {
		wg.Add(1)
		go func(endpoint models.Endpoint) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			result := h.checker.Check(c.Request.Context(), endpoint.URL)
			endpoint.Status = result.Status
			endpoint.StatusCode = result.StatusCode
			endpoint.ResponseTime = result.ResponseTime
			lastChecked := result.LastChecked
			endpoint.LastChecked = &lastChecked
			endpoint.Error = result.Error

			_ = h.store.Update(endpoint)
		}(ep)
	}

	wg.Wait()
	c.JSON(http.StatusOK, h.store.GetAll())
}

// DeleteEndpoint handles DELETE /api/endpoints/:id.
func (h *EndpointHandler) DeleteEndpoint(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if err := h.store.Delete(id); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Endpoint not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete endpoint"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Endpoint deleted successfully",
		"id":      id,
	})
}

func generateID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
