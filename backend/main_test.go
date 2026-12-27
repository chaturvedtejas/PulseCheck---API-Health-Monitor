package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"pulsecheck/backend/handlers"
	"pulsecheck/backend/models"
	"pulsecheck/backend/services"
	"pulsecheck/backend/storage"
)

var testJWTSecret = []byte(strings.Repeat("integration-test-secret-", 2))

func testRouter(t *testing.T) (*gin.Engine, *storage.SQLiteStore) {
	t.Helper()
	store, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "integration.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	checker := services.NewHealthChecker()
	handler := handlers.NewEndpointHandler(store, checker, nil)
	return buildRouter(store, testJWTSecret, handler), store
}

func request(router http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var encoded []byte
	if body != nil {
		encoded, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	req.RemoteAddr = "192.0.2.10:43210"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

type testSession struct {
	Token string `json:"token"`
	User  struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func registerTestUser(t *testing.T, router http.Handler, email string) testSession {
	t.Helper()
	recorder := request(router, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email": email, "password": "Strong-password-123",
	})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var session testSession
	if err := json.Unmarshal(recorder.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestAuthenticationAndProtectedEndpoints(t *testing.T) {
	router, store := testRouter(t)
	if response := request(router, http.MethodGet, "/api/endpoints", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated endpoint list returned %d", response.Code)
	}
	if response := request(router, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email": "not-an-email", "password": "Strong-password-123",
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid email registration returned %d", response.Code)
	}
	if response := request(router, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email": "user@example.com", "password": "short",
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("weak password registration returned %d", response.Code)
	}

	session := registerTestUser(t, router, "User@example.com")
	if duplicate := request(router, http.MethodPost, "/api/auth/register", "", map[string]string{
		"email": "user@example.com", "password": "Strong-password-123",
	}); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate registration returned %d, want 409", duplicate.Code)
	}
	user, err := store.FindUserByEmail("user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if string(user.PasswordHash) == "Strong-password-123" || bcrypt.CompareHashAndPassword(user.PasswordHash, []byte("Strong-password-123")) != nil {
		t.Fatal("account password was not stored as a valid bcrypt hash")
	}

	login := request(router, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "USER@example.com", "password": "Strong-password-123",
	})
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body.String())
	}
	if wrongPassword := request(router, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "user@example.com", "password": "incorrect",
	}); wrongPassword.Code != http.StatusUnauthorized {
		t.Fatalf("invalid login returned %d", wrongPassword.Code)
	}

	if response := request(router, http.MethodGet, "/api/auth/me", session.Token, nil); response.Code != http.StatusOK {
		t.Fatalf("authenticated profile returned %d", response.Code)
	}
	if response := request(router, http.MethodGet, "/api/endpoints", session.Token, nil); response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatalf("authenticated empty endpoint list = %d %s", response.Code, response.Body.String())
	}
	if response := request(router, http.MethodGet, "/api/endpoints", "tampered.token.value", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token returned %d", response.Code)
	}
}

func TestEndpointManagementIsOwnerScopedAndRecordsHistory(t *testing.T) {
	router, store := testRouter(t)
	owner := registerTestUser(t, router, "owner@example.com")
	other := registerTestUser(t, router, "other@example.com")
	ownerEndpoint := models.Endpoint{
		ID: "owner-endpoint", UserID: owner.User.ID, Name: "Owner API",
		URL: "http://127.0.0.1/health", Status: models.StatusDOWN,
		IntervalSeconds: 60, TimeoutSeconds: 5,
	}
	otherEndpoint := models.Endpoint{
		ID: "other-endpoint", UserID: other.User.ID, Name: "Other API",
		URL: "http://127.0.0.1/health", Status: models.StatusDOWN,
		IntervalSeconds: 60, TimeoutSeconds: 5,
	}
	if err := store.AddEndpoint(ownerEndpoint); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEndpoint(otherEndpoint); err != nil {
		t.Fatal(err)
	}

	list := request(router, http.MethodGet, "/api/endpoints", owner.Token, nil)
	var endpoints []models.Endpoint
	if err := json.Unmarshal(list.Body.Bytes(), &endpoints); err != nil {
		t.Fatal(err)
	}
	if list.Code != http.StatusOK || len(endpoints) != 1 || endpoints[0].ID != ownerEndpoint.ID {
		t.Fatalf("owner list leaked another user's endpoint: status=%d endpoints=%+v", list.Code, endpoints)
	}

	for _, action := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/endpoints/" + otherEndpoint.ID + "/history", nil},
		{http.MethodPut, "/api/endpoints/" + otherEndpoint.ID, models.UpdateEndpointRequest{
			Name: "Changed", IntervalSeconds: 60, TimeoutSeconds: 5,
		}},
		{http.MethodDelete, "/api/endpoints/" + otherEndpoint.ID, nil},
	} {
		if response := request(router, action.method, action.path, owner.Token, action.body); response.Code != http.StatusNotFound {
			t.Errorf("%s %s returned %d, want 404: %s", action.method, action.path, response.Code, response.Body.String())
		}
	}
	persisted, err := store.GetEndpoint(other.User.ID, otherEndpoint.ID)
	if err != nil || persisted.Name != "Other API" {
		t.Fatalf("cross-owner update modified data: %+v, %v", persisted, err)
	}

	ownUpdate := request(router, http.MethodPut, "/api/endpoints/"+ownerEndpoint.ID, owner.Token, models.UpdateEndpointRequest{
		Name: "Updated Owner API", IntervalSeconds: 120, TimeoutSeconds: 3, Retries: 2,
	})
	if ownUpdate.Code != http.StatusOK {
		t.Fatalf("owner update returned %d: %s", ownUpdate.Code, ownUpdate.Body.String())
	}
	persisted, err = store.GetEndpoint(owner.User.ID, ownerEndpoint.ID)
	if err != nil || persisted.Name != "Updated Owner API" || persisted.IntervalSeconds != 120 || persisted.TimeoutSeconds != 3 || persisted.Retries != 2 {
		t.Fatalf("owner update did not persist configuration: %+v, %v", persisted, err)
	}

	check := request(router, http.MethodPost, "/api/endpoints/"+ownerEndpoint.ID+"/check", owner.Token, nil)
	if check.Code != http.StatusOK {
		t.Fatalf("health check status = %d, body = %s", check.Code, check.Body.String())
	}
	var checked models.Endpoint
	if err := json.Unmarshal(check.Body.Bytes(), &checked); err != nil {
		t.Fatal(err)
	}
	if checked.Status != models.StatusDOWN || checked.Error == "" || checked.LastChecked == nil {
		t.Fatalf("unsafe target should yield a recorded failure reason: %+v", checked)
	}
	history, err := store.GetHistory(owner.User.ID, ownerEndpoint.ID, 10)
	if err != nil || len(history) != 1 || history[0].Error == "" {
		t.Fatalf("health history not persisted: %+v, %v", history, err)
	}
}

func TestEndpointCreationRejectsSSRFAndInvalidConfiguration(t *testing.T) {
	router, _ := testRouter(t)
	session := registerTestUser(t, router, "ssrf@example.com")
	for _, payload := range []models.CreateEndpointRequest{
		{Name: "Loopback", URL: "http://127.0.0.1/"},
		{Name: "Metadata", URL: "http://169.254.169.254/latest/meta-data/"},
		{Name: "Bad config", URL: "https://8.8.8.8/", IntervalSeconds: 1},
		{Name: "Name injection\r\nX-Test: true", URL: "https://8.8.8.8/"},
	} {
		response := request(router, http.MethodPost, "/api/endpoints", session.Token, payload)
		if response.Code != http.StatusBadRequest {
			t.Errorf("unsafe endpoint payload returned %d: %s", response.Code, response.Body.String())
		}
	}
}

func TestAuthenticationRateLimit(t *testing.T) {
	router, _ := testRouter(t)
	for attempt := 1; attempt <= 11; attempt++ {
		response := request(router, http.MethodPost, "/api/auth/login", "", map[string]string{
			"email": "missing@example.com", "password": "invalid",
		})
		if attempt <= 10 && response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d returned %d, want 401", attempt, response.Code)
		}
		if attempt == 11 && response.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt 11 returned %d, want 429", response.Code)
		}
	}
}

func TestProtectedAPIRateLimit(t *testing.T) {
	router, _ := testRouter(t)
	session := registerTestUser(t, router, "api-limit@example.com")
	for attempt := 1; attempt <= 121; attempt++ {
		response := request(router, http.MethodGet, "/api/auth/me", session.Token, nil)
		if attempt <= 120 && response.Code != http.StatusOK {
			t.Fatalf("protected request %d returned %d, want 200", attempt, response.Code)
		}
		if attempt == 121 && response.Code != http.StatusTooManyRequests {
			t.Fatalf("protected request 121 returned %d, want 429", response.Code)
		}
	}
}

func TestHealthCheckEndpointIsPublic(t *testing.T) {
	router, _ := testRouter(t)
	response := request(router, http.MethodGet, "/api/health", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("health check returned %d", response.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("unexpected health response: %v", body)
	}
}

func TestSchedulerChecksOnlyDueEndpoints(t *testing.T) {
	router, store := testRouter(t)
	session := registerTestUser(t, router, "scheduler@example.com")
	if err := store.AddEndpoint(models.Endpoint{
		ID: "scheduled", UserID: session.User.ID, Name: "Scheduled",
		URL: "http://127.0.0.1/", Status: models.StatusDOWN,
		IntervalSeconds: 3600, TimeoutSeconds: 1,
	}); err != nil {
		t.Fatal(err)
	}
	handler := handlers.NewEndpointHandler(store, services.NewHealthChecker(), nil)
	handler.CheckScheduled(context.Background())
	handler.Wait()
	first, err := store.GetEndpoint(session.User.ID, "scheduled")
	if err != nil || first.LastChecked == nil {
		t.Fatalf("scheduler did not record its first check: %+v, %v", first, err)
	}
	history, err := store.GetHistory(session.User.ID, "scheduled", 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("first scheduled history = %+v, %v", history, err)
	}
	handler.CheckScheduled(context.Background())
	handler.Wait()
	history, err = store.GetHistory(session.User.ID, "scheduled", 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("scheduler repeated a check before interval: count=%d, err=%v", len(history), err)
	}
}

func TestSlowAlertDoesNotBlockAndSurvivesClosedRequest(t *testing.T) {
	router, store := testRouter(t)
	session := registerTestUser(t, router, "alerts@example.com")
	if err := store.AddEndpoint(models.Endpoint{
		ID: "alerting", UserID: session.User.ID, Name: "Alerting", URL: "http://127.0.0.1/", TimeoutSeconds: 1, IntervalSeconds: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	// It was up before; checking the blocked address now reports DOWN, which must send one alert.
	if _, _, err := store.RecordCheck(session.User.ID, "alerting", models.CheckResult{Status: models.StatusUP, LastChecked: "2020-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	release, sent := make(chan struct{}), make(chan error, 2)
	handler := handlers.NewEndpointHandler(store, services.NewHealthChecker(), func(ctx context.Context, ep models.Endpoint, result models.CheckResult) {
		<-release
		sent <- ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/endpoints/alerting/check", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	recorder := httptest.NewRecorder()
	buildRouter(store, testJWTSecret, handler).ServeHTTP(recorder, req) // returns although the alert still waits
	if recorder.Code != http.StatusOK {
		t.Fatalf("check returned %d", recorder.Code)
	}
	cancel()
	close(release)
	handler.Wait()
	if len(sent) != 1 {
		t.Fatalf("%d alerts were sent, want 1", len(sent))
	}
	if err := <-sent; err != nil {
		t.Fatalf("the alert was cancelled with the request: %v", err)
	}
}

func TestSchedulerDoesNotWaitForSlowEndpoints(t *testing.T) {
	router, store := testRouter(t)
	session := registerTestUser(t, router, "slow@example.com")
	for _, id := range []string{"slow", "fast"} {
		if err := store.AddEndpoint(models.Endpoint{
			ID: id, UserID: session.User.ID, Name: id, URL: "http://127.0.0.1/" + id, TimeoutSeconds: 5, IntervalSeconds: 15,
		}); err != nil {
			t.Fatal(err)
		}
	}
	release := make(chan struct{})
	var slowChecks atomic.Int32
	checker := services.NewHealthCheckerWithValidator(func(ctx context.Context, target string) error {
		if strings.HasSuffix(target, "slow") {
			slowChecks.Add(1)
			<-release
		}
		return services.ErrUnsafeTarget
	})
	handler := handlers.NewEndpointHandler(store, checker, nil)
	handler.CheckScheduled(context.Background())
	handler.CheckScheduled(context.Background()) // the slow one is still running and must not start twice
	deadline := time.Now().Add(3 * time.Second)
	for {
		fast, err := store.GetEndpoint(session.User.ID, "fast")
		if err != nil {
			t.Fatal(err)
		}
		if fast.LastChecked != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the fast endpoint waited for the slow one")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	handler.Wait()
	if slowChecks.Load() != 1 {
		t.Fatalf("the slow endpoint was checked %d times at once", slowChecks.Load())
	}
}
