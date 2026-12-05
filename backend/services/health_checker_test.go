package services

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pulsecheck/backend/models"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func response(status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ok")),
		Request:    nil,
	}
}

func TestValidateTargetURLBlocksUnsafeTargets(t *testing.T) {
	for _, target := range []string{
		"http://localhost/",
		"http://127.0.0.1/",
		"http://10.2.3.4/",
		"http://169.254.169.254/",
		"http://168.63.129.16/",
		"http://[::1]/",
		"file:///etc/passwd",
		"http://user:pass@example.com/",
	} {
		t.Run(target, func(t *testing.T) {
			err := ValidateTargetURL(context.Background(), target)
			if err == nil {
				t.Fatalf("ValidateTargetURL(%q) unexpectedly succeeded", target)
			}
		})
	}
	if err := ValidateTargetURL(context.Background(), "https://8.8.8.8/health"); err != nil {
		t.Fatalf("public IP should be accepted: %v", err)
	}
}

func TestCheckRetriesAndTracksLatency(t *testing.T) {
	var calls atomic.Int32
	checker := &HealthChecker{
		validateTarget: func(context.Context, string) error { return nil },
		client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			if calls.Add(1) < 3 {
				return response(http.StatusServiceUnavailable), nil
			}
			return response(http.StatusOK), nil
		})},
	}
	result := checker.CheckWithOptions(context.Background(), "https://service.example/health", 2, 2)
	if calls.Load() != 3 {
		t.Fatalf("made %d requests, want 3", calls.Load())
	}
	if result.Status != models.StatusUP || result.StatusCode == nil || *result.StatusCode != http.StatusOK {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.ResponseTime == nil || *result.ResponseTime < 0 {
		t.Fatalf("response time was not recorded: %+v", result.ResponseTime)
	}
}

func TestCheckTimeoutReasonAndFailureLatency(t *testing.T) {
	checker := &HealthChecker{
		validateTarget: func(context.Context, string) error { return nil },
		client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		})},
	}
	start := time.Now()
	result := checker.CheckWithOptions(context.Background(), "https://slow.example/", 1, 0)
	if time.Since(start) < time.Second {
		t.Fatal("configured timeout returned before its deadline")
	}
	if result.Status != models.StatusDOWN || !strings.Contains(result.Error, "timed out") {
		t.Fatalf("unexpected timeout result: %+v", result)
	}
	if result.ResponseTime == nil {
		t.Fatal("response time should be recorded for network failures")
	}
}

func TestRedirectToPrivateAddressIsBlocked(t *testing.T) {
	var calls atomic.Int32
	checker := NewHealthChecker()
	checker.validateTarget = func(context.Context, string) error { return nil }
	checker.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		response := response(http.StatusFound)
		response.Header.Set("Location", "http://127.0.0.1/admin")
		return response, nil
	})
	result := checker.CheckWithOptions(context.Background(), "https://public.example/", 2, 0)
	if result.Status != models.StatusDOWN || !strings.Contains(result.Error, "localhost, private, and internal") {
		t.Fatalf("redirect was not blocked with an SSRF-safe failure reason: %+v", result)
	}
	if calls.Load() != 1 {
		t.Fatalf("followed redirect: got %d outbound requests", calls.Load())
	}
}
