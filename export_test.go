// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package tsaiclient

// Import packages.
import "net/http" // Import the http package for HTTP requests.

// These function aliases expose package internals to external tests.
var (
	ValidateHTTPSURL        = validateHTTPSURL        // Exports validateHTTPSURL for external tests.
	StatusAdvice            = statusAdvice            // Exports statusAdvice for external tests.
	StatusError             = statusError             // Exports statusError for external tests.
	ValidHostname           = validHostname           // Exports validHostname for external tests.
	IsValidCategory         = isValidCategory         // Exports isValidCategory for external tests.
	OpenRouterProviderError = openRouterProviderError // Exports openRouterProviderError for external tests.
	IsValidHeaderValue      = isValidHeaderValue      // Exports isValidHeaderValue for external tests.
	StripCodeFences         = stripCodeFences         // Exports stripCodeFences for external tests.
)

// These type aliases let external tests construct OpenRouter error fixtures.
type (
	OpenRouterErrorMetadata = openRouterErrorMetadata // Exports openRouterErrorMetadata for external tests.
	OpenRouterError         = openRouterError         // Exports openRouterError for external tests.
)

// GetSessionID returns the session ID of req, or an empty string if req is nil.
func (req *Request) GetSessionID() string {
	// Read the stored session ID only when req is non-nil.
	if req != nil {
		return req.sessionID
	}
	// Return an empty string when the request is nil.
	return ""
}

// GetTemperature returns the mutable temperature pointer of cfg for tests,
// or nil if cfg or its temperature is unset.
func (cfg *Config) GetTemperature() *float64 {
	// Return nil when the configuration is nil.
	if cfg == nil {
		// Indicate that no temperature is available.
		return nil
	}
	// Expose the stored pointer so tests can verify independent copies.
	return cfg.temperature
}

// MaxResponseBytes is the maximum number of bytes read from a response body.
const MaxResponseBytes = maxResponseBytes

// SetHTTPDo replaces the package-wide HTTP execution seam and returns a
// function that restores it. Use only in serial tests and register the
// returned function with t.Cleanup.
func SetHTTPDo(fn func(*http.Request) (*http.Response, error)) func() {
	// Save the previous HTTP execution function.
	prev := httpDo
	// Install the replacement HTTP execution function.
	httpDo = fn
	// Return a function that restores the previous HTTP execution function.
	return func() {
		// Restore the HTTP execution function that was active before the swap.
		httpDo = prev
	}
}

// NewBareClient constructs a Client without validation for testing defensive guards.
func NewBareClient(cfg *Config, provider Provider) *Client {
	// Return a Client with the raw fields.
	return &Client{cfg: cfg, provider: provider}
}
