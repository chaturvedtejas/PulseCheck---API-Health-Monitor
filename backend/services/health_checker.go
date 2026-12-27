package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"pulsecheck/backend/models"
)

const (
	defaultCheckTimeout = 5 * time.Second
	maxCheckTimeout     = 60 * time.Second
)

var (
	// ErrInvalidURL indicates a malformed or unsupported URL.
	ErrInvalidURL = errors.New("please enter a valid HTTP or HTTPS URL")
	// ErrUnsafeTarget indicates the URL points to localhost, a private IP, or an internal network.
	ErrUnsafeTarget = errors.New("target URL is not allowed: localhost, private, and internal network addresses are blocked")
)

// privateCIDRs holds additional reserved/special-use IP ranges beyond Go's standard helpers.
var privateCIDRs = func() []*net.IPNet {
	cidrs := []string{
		"0.0.0.0/8",          // Current network
		"100.64.0.0/10",      // Shared Address Space (CGNAT)
		"192.0.0.0/24",       // IETF Protocol Assignments
		"192.0.2.0/24",       // TEST-NET-1
		"198.18.0.0/15",      // Benchmarking
		"198.51.100.0/24",    // TEST-NET-2
		"203.0.113.0/24",     // TEST-NET-3
		"240.0.0.0/4",        // Reserved for future use
		"255.255.255.255/32", // Limited broadcast
		"168.63.129.16/32",   // Azure platform virtual IP
		"100::/64",           // Discard-Only
		"2001:db8::/32",      // Documentation
	}
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		_, ipNet, err := net.ParseCIDR(cidr)
		if err == nil {
			nets = append(nets, ipNet)
		}
	}
	return nets
}()

// CheckResult is retained as an alias for callers of the health checker.
type CheckResult = models.CheckResult

// HealthChecker performs SSRF-safe HTTP GET health checks.
type HealthChecker struct {
	client         *http.Client
	validateTarget func(context.Context, string) error
}

// NewHealthChecker builds a client with SSRF dial and redirect protection.
func NewHealthChecker() *HealthChecker {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return ErrUnsafeTarget
			}
			ip := net.ParseIP(host)
			if ip == nil || isUnsafeIP(ip) {
				return ErrUnsafeTarget
			}
			return nil
		},
	}

	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   maxCheckTimeout,
		ResponseHeaderTimeout: maxCheckTimeout,
		Proxy:                 nil, // Never route through an internal proxy
	}

	client := &http.Client{
		Timeout:   maxCheckTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			if err := ValidateTargetURL(req.Context(), req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}

	return &HealthChecker{client: client, validateTarget: ValidateTargetURL}
}

// NewHealthCheckerWithValidator replaces the address check that runs before a request; used by tests.
// The connection itself still refuses private addresses.
func NewHealthCheckerWithValidator(validate func(context.Context, string) error) *HealthChecker {
	checker := NewHealthChecker()
	checker.validateTarget = validate
	return checker
}

// isUnsafeIP returns true for loopback, private, link-local, multicast, unspecified, or reserved IPs.
func isUnsafeIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	for _, block := range privateCIDRs {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

// isUnsafeHostname checks for localhost and internal domain suffixes.
func isUnsafeHostname(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "" {
		return true
	}
	if h == "localhost" ||
		strings.HasSuffix(h, ".localhost") ||
		strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") ||
		strings.HasSuffix(h, ".arpa") ||
		h == "metadata" ||
		h == "metadata.google.internal" {
		return true
	}
	return false
}

// ValidateTargetURL validates URL format, scheme, and blocks localhost/private/internal targets.
func ValidateTargetURL(ctx context.Context, rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ErrInvalidURL
	}

	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return ErrInvalidURL
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ErrInvalidURL
	}

	if parsed.User != nil {
		return ErrInvalidURL
	}

	host := parsed.Hostname()
	if host == "" {
		return ErrInvalidURL
	}

	if isUnsafeHostname(host) {
		return ErrUnsafeTarget
	}

	// If host is an IP literal, validate it directly.
	if ip := net.ParseIP(host); ip != nil {
		if isUnsafeIP(ip) {
			return ErrUnsafeTarget
		}
		return nil
	}

	// Resolve hostnames and block if any resolved address is unsafe.
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	ips, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("target hostname could not be resolved")
	}
	for _, addr := range ips {
		if isUnsafeIP(addr.IP) {
			return ErrUnsafeTarget
		}
	}

	return nil
}

// Check executes a context-aware HTTP GET request against the target URL and returns its health status.
func (hc *HealthChecker) Check(ctx context.Context, targetURL string) CheckResult {
	return hc.CheckWithOptions(ctx, targetURL, int(defaultCheckTimeout.Seconds()), 0)
}

// CheckWithOptions performs bounded retries using the endpoint's timeout configuration.
func (hc *HealthChecker) CheckWithOptions(ctx context.Context, targetURL string, timeoutSeconds, retries int) CheckResult {
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if timeoutSeconds < 1 || timeoutSeconds > int(maxCheckTimeout.Seconds()) {
		timeoutSeconds = int(defaultCheckTimeout.Seconds())
	}
	if retries < 0 {
		retries = 0
	}
	if retries > 5 {
		retries = 5
	}
	validate := hc.validateTarget
	if validate == nil {
		validate = ValidateTargetURL
	}
	validationCtx, cancelValidation := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
	err := validate(validationCtx, targetURL)
	cancelValidation()
	if err != nil {
		return CheckResult{
			Status:       models.StatusDOWN,
			StatusCode:   nil,
			ResponseTime: nil,
			LastChecked:  checkedAt,
			Error:        err.Error(),
		}
	}

	var lastResult CheckResult
	for attempt := 0; attempt <= retries; attempt++ {
		lastResult = hc.checkOnce(ctx, targetURL, time.Duration(timeoutSeconds)*time.Second, checkedAt)
		if lastResult.Status == models.StatusUP || ctx.Err() != nil || attempt == retries {
			return lastResult
		}
		delay := time.Duration(attempt+1) * 250 * time.Millisecond
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			lastResult.Error = "Check cancelled"
			lastResult.LastChecked = time.Now().UTC().Format(time.RFC3339)
			return lastResult
		case <-timer.C:
		}
	}
	return lastResult
}

func (hc *HealthChecker) checkOnce(ctx context.Context, targetURL string, timeout time.Duration, checkedAt string) CheckResult {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return CheckResult{Status: models.StatusDOWN, LastChecked: checkedAt, Error: "Failed to build HTTP request"}
	}
	req.Header.Set("User-Agent", "PulseCheck-Monitor/1.0")

	start := time.Now()
	resp, err := hc.client.Do(req)
	elapsedMs := time.Since(start).Milliseconds()

	if err != nil {
		return CheckResult{
			Status:       models.StatusDOWN,
			ResponseTime: &elapsedMs,
			LastChecked:  checkedAt,
			Error:        simplifyError(err, timeout),
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))

	code := resp.StatusCode
	status := models.StatusDOWN
	errMsg := ""
	if code >= 200 && code <= 399 {
		status = models.StatusUP
	} else {
		errMsg = fmt.Sprintf("HTTP %d %s", code, http.StatusText(code))
	}

	return CheckResult{
		Status:       status,
		StatusCode:   &code,
		ResponseTime: &elapsedMs,
		LastChecked:  checkedAt,
		Error:        errMsg,
	}
}

// SendWebhook sends a small status-transition notification without following redirects.
func (hc *HealthChecker) SendWebhook(ctx context.Context, targetURL string, payload []byte) error {
	validate := hc.validateTarget
	if validate == nil {
		validate = ValidateTargetURL
	}
	if err := validate(ctx, targetURL); err != nil {
		return err
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, targetURL, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "PulseCheck-Monitor/1.0")
	client := *hc.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func simplifyError(err error, timeout time.Duration) string {
	if errors.Is(err, ErrUnsafeTarget) {
		return ErrUnsafeTarget.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return fmt.Sprintf("Request timed out after %s", timeout)
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return fmt.Sprintf("DNS lookup failed for %s", dnsErr.Name)
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "Connection failed: target unreachable"
	}
	return "Request failed: target did not complete an HTTP response"
}
