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

const checkTimeout = 5 * time.Second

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

// CheckResult holds the outcome of a single HTTP health check.
type CheckResult struct {
	Status       string
	StatusCode   *int
	ResponseTime *int64
	LastChecked  string
	Error        string
}

// HealthChecker performs SSRF-safe HTTP GET health checks.
type HealthChecker struct {
	client *http.Client
}

// NewHealthChecker builds an HTTP client with a 5-second timeout and SSRF dial/redirect protection.
func NewHealthChecker() *HealthChecker {
	dialer := &net.Dialer{
		Timeout:   checkTimeout,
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
		TLSHandshakeTimeout:   checkTimeout,
		ResponseHeaderTimeout: checkTimeout,
		Proxy:                 nil, // Never route through an internal proxy
	}

	client := &http.Client{
		Timeout:   checkTimeout,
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

	return &HealthChecker{client: client}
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
	if err == nil {
		for _, addr := range ips {
			if isUnsafeIP(addr.IP) {
				return ErrUnsafeTarget
			}
		}
	}

	return nil
}

// Check executes a context-aware HTTP GET request against the target URL and returns its health status.
func (hc *HealthChecker) Check(ctx context.Context, targetURL string) CheckResult {
	checkedAt := time.Now().UTC().Format(time.RFC3339)

	if err := ValidateTargetURL(ctx, targetURL); err != nil {
		return CheckResult{
			Status:       models.StatusDOWN,
			StatusCode:   nil,
			ResponseTime: nil,
			LastChecked:  checkedAt,
			Error:        err.Error(),
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return CheckResult{
			Status:       models.StatusDOWN,
			StatusCode:   nil,
			ResponseTime: nil,
			LastChecked:  checkedAt,
			Error:        "Failed to build HTTP request",
		}
	}
	req.Header.Set("User-Agent", "PulseCheck-Monitor/1.0")

	start := time.Now()
	resp, err := hc.client.Do(req)
	elapsedMs := time.Since(start).Milliseconds()

	if err != nil {
		return CheckResult{
			Status:       models.StatusDOWN,
			StatusCode:   nil,
			ResponseTime: nil,
			LastChecked:  checkedAt,
			Error:        simplifyError(err),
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

func simplifyError(err error) string {
	if errors.Is(err, ErrUnsafeTarget) {
		return ErrUnsafeTarget.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return "Request timed out after 5s"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return fmt.Sprintf("DNS lookup failed for %s", dnsErr.Name)
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "Connection failed: target unreachable"
	}
	return err.Error()
}
