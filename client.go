// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

// Package tsaiclient provides a lightweight, provider-agnostic client for
// unified AI chat-completion integration. A Client combines a validated
// Config—model, token cap, optional temperature, reasoning effort, and per-call
// timeout, with a Provider that formats requests and normalizes responses,
// and completes prompts through a single deadline-bounded Complete call.
// Results include content, requested reasoning effort, truncation status,
// and token Usage accounting. CompleteJSON decodes the content further into the
// standard structured Envelope of findings and confidence. All inputs are
// validated up front, response bodies are capped, and errors carry
// actionable guidance without echoing credentials. The built-in OpenRouter
// provider reads its API key from the OPENROUTER_API_KEY environment variable
// and supports strict privacy mode that restricts routing to Zero Data
// Retention endpoints and forbids upstream data collection. Complete leaves
// retries of transient failures to the caller.
package tsaiclient

// Import packages.
import (
	"context"  // Import the context package for cancellation.
	"io"       // Import the io package for reading response bodies.
	"net/http" // Import the http package for HTTP requests.

	"github.com/thorsphere/lpstats" // Import the lpstats package for floating-point pointers.
	"github.com/thorsphere/tserr"   // Import the tserr package for error handling.
)

// Client holds a configured Provider and its configuration.
// The zero value is not usable; construct instances with NewClient.
type Client struct {
	provider Provider // The AI backend implementation.
	cfg      *Config  // The validated client configuration.
}

// Result holds a normalized completion response.
type Result struct {
	Content         string // The raw text returned by the model.
	Model           string // The identifier of the model that actually served the call, as reported by the provider; empty when the provider reported none.
	ReasoningEffort string // The configured effort for the request; empty when unset. It does not indicate what the provider used.
	Truncated       bool   // True when generation hit MaxCompletionTokens (finish_reason == "length").
	Usage           Usage  // Token counts and cost for logging/metering.
}

// Usage is the normalized token and cost accounting reported by a provider for
// one chat completion. The zero value means the provider reported no usage.
type Usage struct {
	PromptTokens     int     // The number of tokens in the prompt.
	CompletionTokens int     // The number of tokens in the completion.
	ReasoningTokens  int     // The reasoning tokens generated; zero means not reported.
	TotalTokens      int     // The total number of tokens billed for the call.
	Cost             float64 // The completion cost in USD; zero means not reported.
}

// defaultHTTPClient is the HTTP client used for provider chat requests.
// Per-call deadlines are enforced through the request context, not the client.
var defaultHTTPClient = &http.Client{}

// httpDo is the package-level seam for executing HTTP requests.
var httpDo = defaultHTTPClient.Do

// copyClientConfig returns an independent copy of the non-nil cfg.
func copyClientConfig(cfg *Config) Config {
	// Copy the scalar settings.
	cfgCopy := *cfg
	// Copy the optional temperature so the configurations do not share its value.
	cfgCopy.temperature = lpstats.CopyFloatPtr(cfg.temperature)
	// Return the independent configuration.
	return cfgCopy
}

// NewClient returns a Client configured with provider and an independent copy
// of cfg. It returns an error if cfg or provider is nil or invalid.
func NewClient(cfg *Config, provider Provider) (*Client, error) {
	// Return an error if the configuration is nil.
	if cfg == nil {
		return nil, tserr.Empty("config")
	}
	// Return an error if the configuration is invalid.
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	// Return an error if the provider is not set.
	if provider == nil {
		return nil, tserr.Empty("provider")
	}
	// Return an error if the provider is invalid.
	if err := provider.Validate(); err != nil {
		return nil, err
	}
	// Snapshot the caller configuration for use across completions.
	cfgCopy := copyClientConfig(cfg)
	// Return the initialized client.
	return &Client{cfg: &cfgCopy, provider: provider}, nil
}

// Complete sends req to the configured provider using ctx and returns the
// normalized Result. On success, ReasoningEffort reflects the request
// configuration, not the effort actually used by the provider. It returns an
// error if the receiver, ctx, or req is nil
// or invalid, or if the request fails or the response is unusable. Complete
// does not retry transient failures. The earlier of the ctx deadline and the
// configured timeout bounds the HTTP request and response body read. Provider
// validation, request building, and response parsing run synchronously; the
// client cannot interrupt provider code that does not honor cancellation.
func (c *Client) Complete(ctx context.Context, req *Request) (Result, error) {
	// Return an error if the client is nil.
	if c == nil {
		return Result{}, tserr.NilPtr()
	}
	// Return an error if the request is nil.
	if req == nil {
		return Result{}, tserr.NilPtr()
	}
	// Return an error if the request is invalid.
	if err := req.Validate(); err != nil {
		return Result{}, err
	}
	// Return an error if the provider is nil.
	if c.provider == nil {
		return Result{}, tserr.Empty("provider")
	}
	// Return an error if the provider is invalid.
	if err := c.provider.Validate(); err != nil {
		return Result{}, err
	}
	// Return an error if the configuration is invalid.
	if err := c.cfg.Validate(); err != nil {
		return Result{}, err
	}
	// Return an error if the context is nil.
	if ctx == nil {
		return Result{}, tserr.Empty("context")
	}
	// Return an error if the context is already canceled or expired.
	if err := ctx.Err(); err != nil {
		return Result{}, tserr.ContextDone(err)
	}
	// Resolve the effective per-call timeout from the configuration.
	timeout := c.cfg.timeout
	// Fall back to the default timeout when none is configured.
	if timeout == 0 {
		timeout = defaultTimeout
	}
	// Bound the call with a deadline and release it when Complete returns.
	ctx, cancel := context.WithTimeout(ctx, timeout)
	// Release the timer resources when the call finishes.
	defer cancel()
	// Isolate the client configuration from provider mutations during this call.
	cfg := copyClientConfig(c.cfg)
	// Build the HTTP request for the configured provider.
	httpReq, err := c.provider.BuildHTTPRequest(ctx, &cfg, req)
	// Return an empty result and an error if building request fails.
	if err != nil {
		return Result{}, err
	}
	// Return an error if the HTTP request is nil.
	if httpReq == nil {
		return Result{}, tserr.Empty("http request")
	}
	// Do not start HTTP if the call was canceled or expired during request construction.
	if err := ctx.Err(); err != nil {
		// Preserve the context error for errors.Is checks.
		return Result{}, tserr.ContextDone(err)
	}
	// Read the deadline guaranteed by WithTimeout.
	deadline, _ := ctx.Deadline()
	// Bound even a detached provider request, preserving its values and any earlier deadline.
	httpCtx, cancelHTTP := context.WithDeadline(httpReq.Context(), deadline)
	// Release the HTTP deadline resources when Complete returns.
	defer cancelHTTP()
	// Forward cancellation even when the provider did not use the supplied context.
	stop := context.AfterFunc(ctx, func() {
		// Let the HTTP deadline itself signal expiry as DeadlineExceeded.
		if ctx.Err() == context.Canceled {
			// Cancel the HTTP request when the caller explicitly canceled.
			cancelHTTP()
		}
	})
	// Unregister the cancellation callback when it is no longer needed.
	defer stop()
	// Send the HTTP request.
	resp, err := httpDo(httpReq.WithContext(httpCtx))
	// Return an empty result and an error if sending request fails.
	if err != nil {
		return Result{}, tserr.Op(&tserr.OpArgs{Op: "send request", Fn: c.provider.Name(), Err: err})
	}
	// Return an error if the HTTP response or its body is nil.
	if resp == nil || resp.Body == nil {
		return Result{}, tserr.Empty("http response")
	}
	// Close the response body after reading.
	defer resp.Body.Close()
	// Return an error early when Content-Length already declares an oversized body.
	if resp.ContentLength > maxResponseBytes {
		return Result{}, tserr.TooLarge(&tserr.TooLargeArgs{
			F:        "response body",
			Actual:   resp.ContentLength, // The exact size declared by the provider.
			MaxBytes: maxResponseBytes,
		})
	}
	// Read the response body, limiting it to maxResponseBytes.
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	// Return an empty result and an error if reading the response body fails.
	if err != nil {
		return Result{}, tserr.Op(&tserr.OpArgs{Op: "read body", Fn: c.provider.Name(), Err: err})
	}
	// Return an error if the response body exceeds the maximum allowed size.
	if len(respBody) > maxResponseBytes {
		return Result{}, tserr.TooLarge(&tserr.TooLargeArgs{
			F:        "response body",
			Actual:   int64(len(respBody)), // The bytes read before the cutoff, a lower bound on the true size.
			MaxBytes: maxResponseBytes,
		})
	}
	// Parse the HTTP response body into a normalized Result.
	res, err := c.provider.ParseHTTPResponse(resp.StatusCode, respBody)
	// Preserve the provider's partial result and error when parsing fails.
	if err != nil {
		return res, err
	}
	// Record the configured effort without inferring what the provider used.
	res.ReasoningEffort = c.cfg.reasoningEffort
	// Return the completion with its request metadata.
	return res, nil
}
