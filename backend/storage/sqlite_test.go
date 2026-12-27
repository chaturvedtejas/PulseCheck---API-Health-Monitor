package storage

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pulsecheck/backend/models"
)

func testStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := OpenSQLite(filepath.Join(t.TempDir(), "pulsecheck-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	return store
}

func createTestUser(t *testing.T, store *SQLiteStore, id, email string) {
	t.Helper()
	if err := store.CreateUser(models.User{ID: id, Email: email, PasswordHash: []byte("hash"), CreatedAt: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteOwnershipHistoryAndDuplicateScope(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-a", "a@example.com")
	createTestUser(t, store, "user-b", "b@example.com")
	endpointA := models.Endpoint{
		ID: "endpoint-a", UserID: "user-a", Name: "Service A", URL: "https://api.example.com",
		IntervalSeconds: 60, TimeoutSeconds: 5, Retries: 1,
	}
	if err := store.AddEndpoint(endpointA); err != nil {
		t.Fatal(err)
	}
	endpointB := models.Endpoint{
		ID: "endpoint-b", UserID: "user-b", Name: "Service B", URL: "https://api.example.com/",
		IntervalSeconds: 60, TimeoutSeconds: 5,
	}
	if err := store.AddEndpoint(endpointB); err != nil {
		t.Fatalf("same URL should be allowed for another owner: %v", err)
	}
	if err := store.AddEndpoint(models.Endpoint{
		ID: "endpoint-a2", UserID: "user-a", URL: "https://API.example.com/",
		IntervalSeconds: 60, TimeoutSeconds: 5,
	}); !errors.Is(err, ErrDuplicateURL) {
		t.Fatalf("duplicate owner URL error = %v, want ErrDuplicateURL", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	code := 200
	duration := int64(42)
	updated, _, err := store.RecordCheck("user-a", endpointA.ID, models.CheckResult{
		Status: models.StatusUP, StatusCode: &code, ResponseTime: &duration, LastChecked: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.StatusUP || updated.ResponseTime == nil || *updated.ResponseTime != duration {
		t.Fatalf("unexpected endpoint after health check: %+v", updated)
	}
	if len(updated.History) != 1 || updated.History[0].Status != models.StatusUP {
		t.Fatalf("endpoint response did not include its check history: %+v", updated.History)
	}
	history, err := store.GetHistory("user-a", endpointA.ID, 10)
	if err != nil || len(history) != 1 || history[0].StatusCode == nil || *history[0].StatusCode != code {
		t.Fatalf("GetHistory() = %+v, %v", history, err)
	}
	if _, err := store.GetEndpoint("user-a", endpointB.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner GetEndpoint error = %v, want ErrNotFound", err)
	}
	if _, err := store.GetHistory("user-a", endpointB.ID, 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner GetHistory error = %v, want ErrNotFound", err)
	}
	listed, err := store.ListEndpoints("user-a")
	if err != nil || len(listed) != 1 || listed[0].ID != endpointA.ID || listed[0].Uptime != 100 {
		t.Fatalf("ListEndpoints() = %+v, %v", listed, err)
	}
}

func TestSQLiteConcurrentHealthHistoryWrites(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-a", "a@example.com")
	ep := models.Endpoint{ID: "endpoint-a", UserID: "user-a", URL: "https://api.example.com", IntervalSeconds: 60, TimeoutSeconds: 5}
	if err := store.AddEndpoint(ep); err != nil {
		t.Fatal(err)
	}

	const checks = 12
	var wg sync.WaitGroup
	errs := make(chan error, checks)
	for i := 0; i < checks; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			status := models.StatusUP
			if index%2 == 0 {
				status = models.StatusDOWN
			}
			_, _, err := store.RecordCheck("user-a", ep.ID, models.CheckResult{
				Status: status, LastChecked: time.Now().UTC().Format(time.RFC3339),
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	history, err := store.GetHistory("user-a", ep.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != checks {
		t.Fatalf("got %d persisted checks, want %d", len(history), checks)
	}
}

func TestSQLiteUserLookupIsCaseInsensitive(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-a", "a@example.com")
	user, err := store.FindUserByEmail("A@EXAMPLE.COM")
	if err != nil || user.ID != "user-a" {
		t.Fatalf("FindUserByEmail() = %+v, %v", user, err)
	}
}

func TestSQLiteDataPersistsAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persistent.db")
	first, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	createTestUser(t, first, "persisted-user", "persisted@example.com")
	ep := models.Endpoint{
		ID: "persisted-endpoint", UserID: "persisted-user", Name: "Persistent",
		URL: "https://api.example.com", IntervalSeconds: 30, TimeoutSeconds: 2,
	}
	if err := first.AddEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	if _, _, err := first.RecordCheck("persisted-user", ep.ID, models.CheckResult{
		Status: models.StatusUP, LastChecked: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	persisted, err := second.GetEndpoint("persisted-user", ep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Status != models.StatusUP || len(persisted.History) != 1 {
		t.Fatalf("reopened database lost endpoint/check data: %+v", persisted)
	}
}

func TestRecordCheckReportsOnlyRealChanges(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-a", "a@example.com")
	if err := store.AddEndpoint(models.Endpoint{ID: "a", UserID: "user-a", Name: "A", URL: "https://a.example.com"}); err != nil {
		t.Fatal(err)
	}
	record := func(status string) bool {
		t.Helper()
		_, changed, err := store.RecordCheck("user-a", "a", models.CheckResult{Status: status, LastChecked: time.Now().UTC().Format(time.RFC3339)})
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	if record(models.StatusUP) {
		t.Fatal("the first check must not count as a recovery")
	}
	if !record(models.StatusDOWN) || record(models.StatusDOWN) || !record(models.StatusUP) {
		t.Fatal("only a different status is a change")
	}

	// Many checks at the same moment: exactly one may report the change.
	var changes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, changed, err := store.RecordCheck("user-a", "a", models.CheckResult{Status: models.StatusDOWN, LastChecked: time.Now().UTC().Format(time.RFC3339)})
			if err != nil {
				t.Error(err)
			}
			if changed {
				changes.Add(1)
			}
		}()
	}
	wg.Wait()
	if changes.Load() != 1 {
		t.Fatalf("%d checks reported the same change", changes.Load())
	}
}

func TestPruneChecksKeepsRecentHistory(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-a", "a@example.com")
	if err := store.AddEndpoint(models.Endpoint{ID: "a", UserID: "user-a", Name: "A", URL: "https://a.example.com"}); err != nil {
		t.Fatal(err)
	}
	for _, age := range []time.Duration{40 * 24 * time.Hour, 31 * 24 * time.Hour, time.Hour} {
		if _, _, err := store.RecordCheck("user-a", "a", models.CheckResult{
			Status: models.StatusUP, LastChecked: time.Now().Add(-age).UTC().Format(time.RFC3339),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if removed, err := store.PruneChecks(time.Now().Add(-30 * 24 * time.Hour)); err != nil || removed != 2 {
		t.Fatalf("removed %d, %v", removed, err)
	}
	if history, err := store.GetHistory("user-a", "a", 10); err != nil || len(history) != 1 {
		t.Fatalf("history = %+v, %v", history, err)
	}
}

func TestEndpointLimitPerUser(t *testing.T) {
	store := testStore(t)
	createTestUser(t, store, "user-b", "b@example.com")
	createTestUser(t, store, "user-a", "a@example.com")
	add := func(user string, i int) error {
		id := fmt.Sprintf("%s-%d", user, i)
		return store.AddEndpoint(models.Endpoint{ID: id, UserID: user, Name: id, URL: "https://example.com/" + id})
	}
	for i := 0; i < MaxEndpointsPerUser; i++ {
		if err := add("user-a", i); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("user-a", MaxEndpointsPerUser); !errors.Is(err, ErrTooManyEndpoints) {
		t.Fatalf("error = %v, want ErrTooManyEndpoints", err)
	}
	if err := add("user-b", 0); err != nil {
		t.Fatalf("another account must not be affected: %v", err)
	}
}
