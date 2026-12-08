// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package tsaiclient

// Import packages.
import (
	"context"  // Import the context package for cancellation.
	"fmt"      // Import the fmt package for formatting.
	"net"      // Import the net package for IP address parsing.
	"net/http" // Import the http package for HTTP requests.
	"net/url"  // Import the url package for URL parsing.
	"strconv"  // Import the strconv package for numeric port validation.
	"strings"  // Import the strings package for string operations.
	"unicode"  // Import the unicode package for Unicode character classification.

	"github.com/thorsphere/tserr" // Import the tserr package for error handling.
)

// Provider HTTP status codes, TCP port bounds, and DNS name length limits.
const (
	statusEdgeTimeout        = 524   // The non-standard status code edge networks (e.g. Cloudflare) return when the upstream provider timed out.
	statusProviderOverloaded = 529   // The non-standard status code the provider returns when its upstream is temporarily overloaded.
	minPort                  = 1     // The minimum valid TCP port number.
	maxPort                  = 65535 // The maximum valid TCP port number.
	maxDNSLabelLength        = 63    // The maximum length of a single DNS label in bytes.
	maxDNSNameLength         = 253   // The maximum length of a fully qualified DNS name in bytes.
)

// Provider describes how to format requests for and parse responses from an AI backend and
// how to handle privacy-related settings.
// BuildHTTPRequest receives a per-call copy of the client configuration and
// should use ctx to honor cancellation while building the request.
// Callers must not pass a typed-nil Provider. Implementations with nilable
// receivers should have Validate return an error for a nil receiver.
type Provider interface {
	Name() string                                                                           // The provider name used in error contexts.
	EnablePrivacy() error                                                                   // Enable strict privacy mode for the provider.
	Validate() error                                                                        // Validate the provider configuration.
	BuildHTTPRequest(ctx context.Context, cfg *Config, req *Request) (*http.Request, error) // Build an HTTP request for the provider.
	ParseHTTPResponse(statusCode int, body []byte) (Result, error)                          // Parse an HTTP response from the provider.
}

// validateHTTPSURL returns an error if rawURL is empty, contains whitespace,
// cannot be parsed as a hierarchical HTTPS URL with a valid host and optional
// port, or contains user credentials, a query string, or a fragment. The
// parameter field names the URL setting in returned errors. Errors describe
// why validation failed without echoing any part of rawURL.
func validateHTTPSURL(field, rawURL string) error {
	// Return an error if the URL is empty or whitespace-only.
	if strings.TrimSpace(rawURL) == "" {
		return tserr.Empty(field)
	}
	// Build format errors without exposing the URL or the parser's error text.
	invalidURL := func(detail string) error {
		// Return the setting name and reason with a fully redacted value.
		return tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      field,
			Value:  "<redacted>",
			Detail: detail,
		})
	}
	// Return an error if the URL contains any whitespace.
	if strings.ContainsFunc(rawURL, unicode.IsSpace) {
		return invalidURL("unexpected whitespace")
	}
	// Parse the URL to inspect its components.
	u, err := url.Parse(rawURL)
	// Return an error if the URL cannot be parsed.
	if err != nil {
		return invalidURL("malformed URL")
	}
	// Return an error if the URL is opaque rather than hierarchical.
	if u.Opaque != "" {
		return invalidURL("unexpected opaque URL")
	}
	// Return an error if the URL does not use HTTPS.
	if u.Scheme != "https" {
		return invalidURL("expected scheme https")
	}
	// Return an error if the URL contained user credentials.
	if u.User != nil {
		return invalidURL("unexpected user credentials")
	}
	// Extract the hostname once, without URL brackets or an explicit port.
	host := u.Hostname()
	// Return an error if the URL has no host.
	if host == "" {
		return invalidURL("expected a host")
	}
	// Return an error if the host is neither an IP literal nor a valid DNS name.
	if !validHostname(host) {
		return invalidURL("invalid host")
	}
	// Require brackets for IPv6 literals and disallow them for IPv4 and DNS names.
	if strings.Contains(host, ":") != strings.HasPrefix(u.Host, "[") {
		return invalidURL("host brackets must enclose an IPv6 literal")
	}
	// Return an error if the host has a trailing colon with an empty port.
	if strings.HasSuffix(u.Host, ":") {
		return invalidURL("empty port")
	}
	// Validate the port number when an explicit port is present.
	if portStr := u.Port(); portStr != "" {
		// Parse the port string as an integer.
		port, err := strconv.Atoi(portStr)
		// Return an error if the port overflows or is outside [1, 65535].
		if err != nil || port < minPort || port > maxPort {
			return invalidURL("invalid port")
		}
	}
	// Return an error if the URL contains a query string.
	if u.RawQuery != "" || u.ForceQuery {
		return invalidURL("unexpected query string")
	}
	// Return an error if the URL contains a fragment, including a bare hash.
	if strings.Contains(rawURL, "#") {
		return invalidURL("unexpected fragment")
	}
	// Return no error to indicate success.
	return nil
}

// validHostname reports whether host is an IP literal with an optional IPv6
// zone identifier with a non-empty name, or a DNS name of dot-separated
// labels matching [A-Za-z0-9_-] with no leading or trailing hyphen, each
// label at most maxDNSLabelLength bytes and totalling at most
// maxDNSNameLength bytes, optionally ending in a single trailing dot.
// A zone identifier is accepted only directly after an IPv6 literal.
// Underscores are accepted because internal proxy and container DNS names
// use them.
func validHostname(host string) bool {
	// Record the host without any zone identifier for IP literal validation.
	ipHost := host
	// Strip the IPv6 zone identifier when the host carries one.
	if zone := strings.IndexByte(host, '%'); zone != -1 {
		// Reject an empty zone identifier or a zone identifier on a non-IPv6 host.
		if zone == len(host)-1 || !strings.Contains(host[:zone], ":") {
			return false
		}
		// Keep only the address when checking whether the host is an IP literal.
		ipHost = host[:zone]
	}
	// Return true to indicate the host is an IP literal.
	if net.ParseIP(ipHost) != nil {
		return true
	}
	// Strip a single trailing dot, the root label of a fully qualified DNS name.
	host = strings.TrimSuffix(host, ".")
	// Reject a host that exceeds the DNS name length limit.
	if len(host) > maxDNSNameLength {
		return false
	}
	// Inspect each dot-separated DNS label of the host.
	for _, label := range strings.Split(host, ".") {
		// Reject an empty label.
		if label == "" {
			return false
		}
		// Reject a label that exceeds the DNS label length limit.
		if len(label) > maxDNSLabelLength {
			return false
		}
		// Reject a label that begins or ends with a hyphen.
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		// Inspect each byte of the label.
		for i := 0; i < len(label); i++ {
			// Record the byte under inspection.
			c := label[i]
			// Reject a byte outside letters, digits, hyphens, and underscores.
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
				return false
			}
		}
	}
	// Return true to indicate the host is a valid DNS name.
	return true
}

// statusAdvice returns actionable, human-readable guidance for an HTTP status
// returned by the provider. It returns an empty string when no specific
// guidance applies.
func statusAdvice(status int) string {
	// Select guidance matching the status code.
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		// Return guidance for malformed or invalid request parameters.
		return "check the configured model and provider settings"
	case http.StatusUnauthorized:
		// Return guidance for missing or invalid authentication credentials.
		return "check that the API key is set correctly"
	case http.StatusPaymentRequired:
		// Return guidance when the provider account has insufficient funds.
		return "insufficient credits; add credits to the provider account"
	case http.StatusForbidden:
		// Return guidance when the API key lacks access to the requested resource.
		return "check the API key permissions for this model"
	case http.StatusNotFound:
		// Return guidance when the requested model or endpoint does not exist or is not available. Note that
		// a valid model can also have no Zero Data Retention / data-policy-compliant upstream endpoints available.
		return "check the configured model name and privacy or routing settings"
	case http.StatusRequestEntityTooLarge:
		// Return guidance when the request body exceeds the provider's size limit.
		return "reduce the prompt or request payload size"
	case http.StatusTooManyRequests:
		// Return guidance when the caller has exceeded the provider's rate limit.
		return "rate limited; retry later"
	case http.StatusRequestTimeout, http.StatusGatewayTimeout, statusEdgeTimeout:
		// Return guidance when the request or upstream gateway timed out.
		return "the provider timed out; retry later"
	case http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, statusProviderOverloaded:
		// Return guidance when the provider experiences a transient server failure or overload.
		return "the provider is temporarily unavailable; retry later"
	}
	// Return no guidance for other status codes.
	return ""
}

// statusError returns an error for provider name when a response with status
// carried no usable error message. The returned error advises the caller how
// to recover when guidance applies to status and otherwise reports the status
// as unexpected.
func statusError(name string, status int) error {
	// Return an error carrying the advice when the status has one.
	if advice := statusAdvice(status); advice != "" {
		return tserr.NotAvailable(&tserr.NotAvailableArgs{
			S:   name,
			Err: fmt.Errorf("HTTP %d: %s", status, advice),
		})
	}
	// Return a generic, actionable error for non-2xx statuses without specific advice.
	return tserr.NotAvailable(&tserr.NotAvailableArgs{
		S:   name,
		Err: fmt.Errorf("HTTP %d: unexpected response from the provider; retry later or report the status code", status),
	})
}
