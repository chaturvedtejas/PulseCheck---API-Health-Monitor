package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"pulsecheck/backend/auth"
	"pulsecheck/backend/models"
	"pulsecheck/backend/services"
	"pulsecheck/backend/storage"
)

type EndpointHandler struct {
	store   *storage.SQLiteStore
	checker *services.HealthChecker
	notify  func(context.Context, models.Endpoint, models.CheckResult)

	mu       sync.Mutex
	inFlight map[string]bool // endpoints the scheduler is checking right now
	slots    chan struct{}   // limits scheduled checks that run at the same time
	running  sync.WaitGroup  // scheduled checks and alerts in progress
}

func NewEndpointHandler(store *storage.SQLiteStore, checker *services.HealthChecker, notify func(context.Context, models.Endpoint, models.CheckResult)) *EndpointHandler {
	return &EndpointHandler{
		store: store, checker: checker, notify: notify,
		inFlight: make(map[string]bool), slots: make(chan struct{}, 20),
	}
}

func (h *EndpointHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "pulsecheck-backend", "timestamp": time.Now().UTC().Format(time.RFC3339)})
}

func (h *EndpointHandler) ListEndpoints(c *gin.Context) {
	endpoints, err := h.store.ListEndpoints(userID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve endpoints"})
		return
	}
	c.JSON(http.StatusOK, endpoints)
}

func (h *EndpointHandler) CreateEndpoint(c *gin.Context) {
	var request models.CreateEndpointRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON request body"})
		return
	}
	name, targetURL := strings.TrimSpace(request.Name), strings.TrimSpace(request.URL)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API name must be 1 to 100 characters without line breaks"})
		return
	}
	if len(targetURL) == 0 || len(targetURL) > 2048 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API URL is required and must be 2048 characters or fewer"})
		return
	}
	if err := services.ValidateTargetURL(c.Request.Context(), targetURL); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	configuration, err := validateEndpointConfiguration(request.IntervalSeconds, request.TimeoutSeconds, request.Retries, request.AlertWebhook, request.AlertEmail, c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id, err := generateID()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate endpoint ID"})
		return
	}
	ep := models.Endpoint{
		ID: id, UserID: userID(c), Name: name, URL: targetURL, Status: models.StatusDOWN,
		IntervalSeconds: configuration.IntervalSeconds, TimeoutSeconds: configuration.TimeoutSeconds,
		Retries: configuration.Retries, AlertWebhook: configuration.AlertWebhook, AlertEmail: configuration.AlertEmail,
	}
	if err := h.store.AddEndpoint(ep); err != nil {
		if errors.Is(err, storage.ErrDuplicateURL) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, storage.ErrTooManyEndpoints) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save endpoint"})
		return
	}
	checked, err := h.checkEndpoint(c.Request.Context(), ep)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Endpoint was saved but its initial health check could not be recorded"})
		return
	}
	c.JSON(http.StatusCreated, checked)
}

func (h *EndpointHandler) UpdateEndpoint(c *gin.Context) {
	var request models.UpdateEndpointRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON request body"})
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API name must be 1 to 100 characters without line breaks"})
		return
	}
	configuration, err := validateEndpointConfiguration(request.IntervalSeconds, request.TimeoutSeconds, request.Retries, request.AlertWebhook, request.AlertEmail, c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	ep, err := h.store.GetEndpoint(userID(c), id)
	if err != nil {
		writeEndpointError(c, err, "Failed to retrieve endpoint")
		return
	}
	ep.Name = name
	ep.IntervalSeconds = configuration.IntervalSeconds
	ep.TimeoutSeconds = configuration.TimeoutSeconds
	ep.Retries = configuration.Retries
	ep.AlertWebhook = configuration.AlertWebhook
	ep.AlertEmail = configuration.AlertEmail
	if err := h.store.UpdateEndpoint(userID(c), ep); err != nil {
		writeEndpointError(c, err, "Failed to update endpoint")
		return
	}
	updated, err := h.store.GetEndpoint(userID(c), id)
	if err != nil {
		writeEndpointError(c, err, "Failed to retrieve updated endpoint")
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *EndpointHandler) CheckEndpoint(c *gin.Context) {
	ep, err := h.store.GetEndpoint(userID(c), strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeEndpointError(c, err, "Failed to retrieve endpoint")
		return
	}
	updated, err := h.checkEndpoint(c.Request.Context(), ep)
	if err != nil {
		writeEndpointError(c, err, "Failed to record health check")
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *EndpointHandler) CheckAllEndpoints(c *gin.Context) {
	endpoints, err := h.store.ListEndpoints(userID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve endpoints"})
		return
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)
	errs := make(chan error, len(endpoints))
	ctx := c.Request.Context()
	for _, endpoint := range endpoints {
		wg.Add(1)
		go func(ep models.Endpoint) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errs <- ctx.Err()
				return
			}
			if _, err := h.checkEndpoint(ctx, ep); err != nil {
				errs <- err
			}
		}(endpoint)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "One or more health checks could not be recorded"})
			return
		}
	}
	updated, err := h.store.ListEndpoints(userID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve updated endpoints"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *EndpointHandler) EndpointHistory(c *gin.Context) {
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "History limit must be between 1 and 100"})
			return
		}
		limit = parsed
	}
	history, err := h.store.GetHistory(userID(c), strings.TrimSpace(c.Param("id")), limit)
	if err != nil {
		writeEndpointError(c, err, "Failed to retrieve endpoint history")
		return
	}
	c.JSON(http.StatusOK, history)
}

func (h *EndpointHandler) DeleteEndpoint(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if err := h.store.DeleteEndpoint(userID(c), id); err != nil {
		writeEndpointError(c, err, "Failed to delete endpoint")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Endpoint deleted successfully", "id": id})
}

func (h *EndpointHandler) checkEndpoint(ctx context.Context, ep models.Endpoint) (models.Endpoint, error) {
	result := h.checker.CheckWithOptions(ctx, ep.URL, ep.TimeoutSeconds, ep.Retries)
	if err := ctx.Err(); err != nil {
		return models.Endpoint{}, err
	}
	updated, changed, err := h.store.RecordCheck(ep.UserID, ep.ID, result)
	if err != nil {
		return models.Endpoint{}, err
	}
	if changed && h.notify != nil {
		// In the background and without the request's cancel signal: closing the browser must not lose an alert,
		// and a slow mail server must not hold up the answer.
		h.running.Add(1)
		go func() {
			defer h.running.Done()
			alertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			h.notify(alertCtx, updated, result)
		}()
	}
	return updated, nil
}

// CheckScheduled starts the checks that are due and returns at once, so one slow endpoint never delays the others.
func (h *EndpointHandler) CheckScheduled(ctx context.Context) {
	endpoints, err := h.store.ListScheduledEndpoints()
	if err != nil {
		log.Printf("PulseCheck scheduler could not list endpoints: %v", err)
		return
	}
	for _, endpoint := range endpoints {
		if !isDue(endpoint, time.Now()) || !h.claim(endpoint.ID) {
			continue
		}
		h.running.Add(1)
		go func(ep models.Endpoint) {
			defer h.running.Done()
			defer h.release(ep.ID)
			select {
			case h.slots <- struct{}{}:
				defer func() { <-h.slots }()
			case <-ctx.Done():
				return
			}
			_, err := h.checkEndpoint(ctx, ep)
			if err != nil && ctx.Err() == nil && !errors.Is(err, storage.ErrNotFound) {
				log.Printf("PulseCheck scheduled check failed for endpoint %s: %v", ep.ID, err)
			}
		}(endpoint)
	}
}

// Wait blocks until running scheduled checks and alerts have finished.
func (h *EndpointHandler) Wait() { h.running.Wait() }

func isDue(ep models.Endpoint, now time.Time) bool {
	if ep.LastChecked == nil {
		return true
	}
	last, err := time.Parse(time.RFC3339Nano, *ep.LastChecked)
	return err != nil || now.Sub(last) >= time.Duration(ep.IntervalSeconds)*time.Second
}

func (h *EndpointHandler) claim(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.inFlight[id] {
		return false
	}
	h.inFlight[id] = true
	return true
}

func (h *EndpointHandler) release(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.inFlight, id)
}

func validateEndpointConfiguration(interval, timeout, retries int, webhook, email string, ctx context.Context) (models.CreateEndpointRequest, error) {
	if interval == 0 {
		interval = 60
	}
	if timeout == 0 {
		timeout = 5
	}
	if interval < 15 || interval > 86400 {
		return models.CreateEndpointRequest{}, errors.New("monitoring interval must be between 15 and 86400 seconds")
	}
	if timeout < 1 || timeout > 60 {
		return models.CreateEndpointRequest{}, errors.New("request timeout must be between 1 and 60 seconds")
	}
	if retries < 0 || retries > 5 {
		return models.CreateEndpointRequest{}, errors.New("retries must be between 0 and 5")
	}
	webhook = strings.TrimSpace(webhook)
	if len(webhook) > 2048 {
		return models.CreateEndpointRequest{}, errors.New("alert webhook URL must be 2048 characters or fewer")
	}
	if webhook != "" {
		if err := services.ValidateTargetURL(ctx, webhook); err != nil {
			return models.CreateEndpointRequest{}, errors.New("alert webhook must be a valid public HTTP or HTTPS URL")
		}
	}
	email = strings.TrimSpace(email)
	if len(email) > 254 {
		return models.CreateEndpointRequest{}, errors.New("alert email must be 254 characters or fewer")
	}
	if email != "" {
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return models.CreateEndpointRequest{}, errors.New("alert email must be a valid email address")
		}
	}
	return models.CreateEndpointRequest{
		IntervalSeconds: interval, TimeoutSeconds: timeout, Retries: retries,
		AlertWebhook: webhook, AlertEmail: email,
	}, nil
}

func writeEndpointError(c *gin.Context, err error, fallback string) {
	if errors.Is(err, storage.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Endpoint not found"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
}

func userID(c *gin.Context) string { return c.GetString(auth.UserIDKey) }

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
