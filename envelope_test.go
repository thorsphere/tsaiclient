// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package tsaiclient_test

// Import packages.
import (
	"context"  // Import the context package for request cancellation.
	"io"       // Import the io package for response bodies.
	"net/http" // Import the http package for HTTP responses.
	"slices"   // Import the slices package for finding slice comparison.
	"strings"  // Import the strings package for response bodies.
	"testing"  // Import the testing package for subtests.
	"time"     // Import the time package for bounding completion duration.

	"github.com/thorsphere/tsaiclient" // Import the tsaiclient package for testing.
	"github.com/thorsphere/tserr"      // Import the tserr package for error handling.
)

// TestStripCodeFences tests the code fence stripping helper.
func TestStripCodeFences(t *testing.T) {
	// Run subtests in parallel.
	t.Parallel()
	// Define test cases.
	tests := []struct {
		name  string // The name of the test case.
		input string // The raw model content under test.
		want  string // The expected stripped payload.
	}{
		{
			name:  "plain JSON passes through",
			input: `{"findings":["a"]}`,
			want:  `{"findings":["a"]}`,
		},
		{
			name:  "surrounding whitespace is trimmed",
			input: "  \n{\"findings\":[]} \n",
			want:  `{"findings":[]}`,
		},
		{
			name:  "json fence is stripped",
			input: "```json\n{\"findings\":[]}\n```",
			want:  `{"findings":[]}`,
		},
		{
			name:  "bare fence is stripped",
			input: "```\n{\"findings\":[]}\n```",
			want:  `{"findings":[]}`,
		},
		{
			name:  "CRLF fence lines with whitespace are stripped",
			input: "```json \r\n{}\r\n  ``` \r\n",
			want:  "{}",
		},
		{
			name:  "inline trailing backticks are not a closing fence",
			input: "```json\n{} ```",
			want:  "{} ```",
		},
		{
			name:  "four backticks are not a supported opening fence",
			input: "````json\n{}\n````",
			want:  "````json\n{}\n````",
		},
		{
			name:  "leading newline before fence is tolerated",
			input: "\n```json\n{}\n```",
			want:  "{}",
		},
		{
			name:  "embedded backticks inside fenced JSON are preserved",
			input: "```json\n{\"findings\":[\"```go\\nfmt.Println()\\n```\"]}\n```",
			want:  `{"findings":["` + "```go\\nfmt.Println()\\n```" + `"]}`,
		},
		{
			name:  "opening fence without closing fence returns payload",
			input: "```json\n{\"findings\":[]}",
			want:  `{"findings":[]}`,
		},
		{
			name:  "fence line without newline returns empty payload",
			input: "```json",
			want:  "",
		},
		{
			name:  "empty content returns empty payload",
			input: "",
			want:  "",
		},
	}
	// Iterate over test cases.
	for _, tt := range tests {
		// Run each test case as a parallel subtest.
		t.Run(tt.name, func(t *testing.T) {
			// Run subtest in parallel.
			t.Parallel()
			// Verify the stripped payload matches want.
			if got := tsaiclient.StripCodeFences(tt.input); got != tt.want {
				t.Fatal(tserr.EqualStr(&tserr.EqualStrArgs{
					Var:    "StripCodeFences",
					Actual: got,
					Want:   tt.want,
				}))
			}
		})
	}
}

// TestClientCompleteJSON tests the envelope decoding workflow of
// Client.CompleteJSON.
func TestClientCompleteJSON(t *testing.T) {
	// Create a valid configuration for tests.
	validCfg, err := tsaiclient.NewConfig("open/for-5")
	// Fail the test if creating the configuration fails.
	if err != nil {
		t.Fatal(err)
	}
	// Create a valid request for tests.
	validReq, err := tsaiclient.NewRequest("Hello")
	// Fail the test if creating the request fails.
	if err != nil {
		t.Fatal(err)
	}
	// Create an invalid request with an empty prompt.
	invalidReq := &tsaiclient.Request{}
	// Construct a valid HTTP request to return from the stub provider.
	validHTTPReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.example.com/v1/chat", nil)
	// Fail the test if creating the HTTP request fails.
	if err != nil {
		t.Fatal(err)
	}
	// Record the usage reported by the stub provider for assertions.
	wantUsage := tsaiclient.Usage{PromptTokens: 3, CompletionTokens: 5, ReasoningTokens: 2, TotalTokens: 8, Cost: 0.002}
	// Construct a provider that returns validHTTPReq and a parsed Result carrying the response body as content.
	validProvider := &testProvider{
		buildFn: func(_ context.Context, _ *tsaiclient.Config, _ *tsaiclient.Request) (*http.Request, error) {
			return validHTTPReq, nil
		},
		parseFn: func(statusCode int, body []byte) (tsaiclient.Result, error) {
			return tsaiclient.Result{
				Content:   string(body),
				Truncated: statusCode == http.StatusPartialContent,
				Usage:     wantUsage,
			}, nil
		},
	}
	// Create a valid client for the standard test cases.
	validClient, err := tsaiclient.NewClient(validCfg, validProvider)
	// Fail the test if creating the client fails.
	if err != nil {
		t.Fatal(err)
	}
	// Create a client with an explicitly configured reasoning effort.
	effortClient, err := tsaiclient.NewClient(validCfg.WithReasoningEffort("high"), validProvider)
	// Fail the test if creating the client fails.
	if err != nil {
		t.Fatal(err)
	}
	// Define test cases.
	tests := []struct {
		name        string                // The name of the test case.
		client      *tsaiclient.Client    // The client under test.
		ctx         context.Context       // The context passed to CompleteJSON.
		req         *tsaiclient.Request   // The request passed to CompleteJSON.
		statusCode  int                   // The HTTP status code returned by the stub.
		body        string                // The response body returned by the stub.
		wantJSONRes tsaiclient.JSONResult // The expected result.
		wantErr     bool                  // Whether an error is expected.
	}{
		{
			name:       "valid envelope JSON carries requested reasoning effort",
			client:     effortClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       `{"findings":["a","b"],"confidence":0.5}`,
			wantJSONRes: tsaiclient.JSONResult{
				Envelope:        tsaiclient.Envelope{Findings: []string{"a", "b"}, Confidence: 0.5},
				ReasoningEffort: "high",
				Usage:           wantUsage,
			},
			wantErr: false,
		},
		{
			name:       "fence-wrapped envelope JSON",
			client:     validClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       "```json\n{\"findings\":[\"a\"],\"confidence\":0.25}\n```",
			wantJSONRes: tsaiclient.JSONResult{
				Envelope: tsaiclient.Envelope{Findings: []string{"a"}, Confidence: 0.25},
				Usage:    wantUsage,
			},
			wantErr: false,
		},
		{
			name:       "bare fence-wrapped envelope JSON with boundary confidence",
			client:     validClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       "```\n{\"findings\":[\"a\"],\"confidence\":1.0}\n```",
			wantJSONRes: tsaiclient.JSONResult{
				Envelope: tsaiclient.Envelope{Findings: []string{"a"}, Confidence: 1.0},
				Usage:    wantUsage,
			},
			wantErr: false,
		},
		{
			name:       "extra envelope fields are ignored",
			client:     validClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       `{"findings":["a"],"confidence":0.5,"note":"extra"}`,
			wantJSONRes: tsaiclient.JSONResult{
				Envelope: tsaiclient.Envelope{Findings: []string{"a"}, Confidence: 0.5},
				Usage:    wantUsage,
			},
			wantErr: false,
		},
		{
			name:        "missing findings returns an error",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `{"confidence":0.5}`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:        "null findings returns an error",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `{"findings":null,"confidence":0.5}`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:        "missing confidence returns an error",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `{"findings":["a"]}`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:        "null confidence returns an error",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `{"findings":["a"],"confidence":null}`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:       "explicit empty findings and zero confidence decode without a closing fence",
			client:     validClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       "```json\n{\"findings\":[],\"confidence\":0}",
			wantJSONRes: tsaiclient.JSONResult{
				Envelope: tsaiclient.Envelope{Findings: []string{}},
				Usage:    wantUsage,
			},
		},
		{
			name:       "fenced null is not a JSON object",
			client:     effortClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       "```json\nnull\n```",
			wantJSONRes: tsaiclient.JSONResult{
				ReasoningEffort: "high",
				Usage:           wantUsage,
			},
			wantErr: true,
		},
		{
			name:        "array is not a JSON object",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `[]`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:        "wrong field type does not publish a partially decoded envelope",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        `{"findings":["a"],"confidence":"high"}`,
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:        "inline closing backticks are not stripped",
			client:      validClient,
			ctx:         context.Background(),
			req:         validReq,
			statusCode:  http.StatusOK,
			body:        "```json\n{\"findings\":[],\"confidence\":0} ```",
			wantJSONRes: tsaiclient.JSONResult{Usage: wantUsage},
			wantErr:     true,
		},
		{
			name:       "malformed JSON returns an error",
			client:     validClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusOK,
			body:       "sorry, I cannot comply",
			wantJSONRes: tsaiclient.JSONResult{
				Usage: wantUsage,
			},
			wantErr: true,
		},
		{
			name:       "truncated envelope JSON returns an error with metadata",
			client:     effortClient,
			ctx:        context.Background(),
			req:        validReq,
			statusCode: http.StatusPartialContent,
			body:       `{"findings":["a`,
			wantJSONRes: tsaiclient.JSONResult{
				ReasoningEffort: "high",
				Truncated:       true,
				Usage:           wantUsage,
			},
			wantErr: true,
		},
		{
			name:    "nil client",
			client:  nil,
			ctx:     context.Background(),
			req:     validReq,
			wantErr: true,
		},
		{
			name:    "nil request",
			client:  validClient,
			ctx:     context.Background(),
			req:     nil,
			wantErr: true,
		},
		{
			name:    "nil context",
			client:  validClient,
			req:     validReq,
			wantErr: true,
		},
		{
			name:    "invalid request",
			client:  validClient,
			ctx:     context.Background(),
			req:     invalidReq,
			wantErr: true,
		},
	}
	// Iterate over test cases.
	for _, tt := range tests {
		// Run each test case as a serial subtest because httpDo is a package-level seam.
		t.Run(tt.name, func(t *testing.T) {
			// Install the test HTTP seam returning the case response.
			restore := tsaiclient.SetHTTPDo(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: tt.statusCode,
					Body:       io.NopCloser(strings.NewReader(tt.body)),
				}, nil
			})
			// Restore the previous HTTP execution function when the subtest ends.
			t.Cleanup(restore)
			// Start timing the full call to bound the reported completion duration.
			start := time.Now()
			// Execute CompleteJSON under test.
			got, err := tt.client.CompleteJSON(tt.ctx, tt.req)
			// Verify that the reported duration is positive and fits within the full call, including on error paths.
			if total := time.Since(start); got.Elapsed <= 0 || got.Elapsed > total {
				t.Errorf("CompleteJSON elapsed = %v, want a positive duration no larger than %v", got.Elapsed, total)
			}
			// Check whether an expected error was missing.
			if tt.wantErr && err == nil {
				t.Fatal(tserr.NilFailed("CompleteJSON"))
			}
			// Check whether an unexpected error was returned.
			if !tt.wantErr && err != nil {
				t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "CompleteJSON", Err: err}))
			}
			// Distinguish a successful empty findings array from a nil slice.
			if (got.Envelope.Findings == nil) != (tt.wantJSONRes.Envelope.Findings == nil) {
				t.Errorf("CompleteJSON findings = %#v, want %#v", got.Envelope.Findings, tt.wantJSONRes.Envelope.Findings)
			}
			// Verify the decoded findings match wantJSONRes.
			if !slices.Equal(got.Envelope.Findings, tt.wantJSONRes.Envelope.Findings) {
				t.Errorf("CompleteJSON findings = %v, want %v", got.Envelope.Findings, tt.wantJSONRes.Envelope.Findings)
			}
			// Verify the decoded confidence matches wantJSONRes.
			if got.Envelope.Confidence != tt.wantJSONRes.Envelope.Confidence {
				t.Errorf("CompleteJSON confidence = %v, want %v", got.Envelope.Confidence, tt.wantJSONRes.Envelope.Confidence)
			}
			// Verify the truncation status matches wantJSONRes.
			if got.Truncated != tt.wantJSONRes.Truncated {
				t.Errorf("CompleteJSON truncated = %v, want %v", got.Truncated, tt.wantJSONRes.Truncated)
			}
			// Verify the requested reasoning effort matches wantJSONRes.
			if got.ReasoningEffort != tt.wantJSONRes.ReasoningEffort {
				t.Error(tserr.EqualStr(&tserr.EqualStrArgs{Var: "CompleteJSON reasoning effort", Actual: got.ReasoningEffort, Want: tt.wantJSONRes.ReasoningEffort}))
			}
			// Verify the usage accounting matches wantJSONRes.
			if got.Usage != tt.wantJSONRes.Usage {
				t.Errorf("CompleteJSON usage = %+v, want %+v", got.Usage, tt.wantJSONRes.Usage)
			}
		})
	}
}

// TestCompleteJSONModel tests that CompleteJSON reports the model returned by
// the provider on the JSONResult, and reports an empty model when the provider
// does not report one.
func TestCompleteJSONModel(t *testing.T) {
	// Create a valid configuration.
	validCfg, err := tsaiclient.NewConfig("open/for-5")
	// Fail the test if creating the configuration fails.
	if err != nil {
		t.Fatal(err)
	}
	// Create a valid request for tests.
	validReq, err := tsaiclient.NewRequest("Hello")
	// Fail the test if creating the request fails.
	if err != nil {
		t.Fatal(err)
	}
	// Construct a valid HTTP request to return from the stub provider.
	validHTTPReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.example.com/v1/chat", nil)
	// Fail the test if creating the HTTP request fails.
	if err != nil {
		t.Fatal(err)
	}
	// Define test cases.
	tests := []struct {
		name      string // The name of the test case.
		model     string // The model reported by the stub provider.
		wantModel string // The model expected on the returned JSONResult.
	}{
		{
			name:      "provider reports the used model",
			model:     "closedai/ghj-5",
			wantModel: "closedai/ghj-5",
		},
		{
			name:      "provider reports no model",
			model:     "",
			wantModel: "",
		},
	}
	// Iterate over test cases.
	for _, tt := range tests {
		// Run each test case as a serial subtest because httpDo is a package-level seam.
		t.Run(tt.name, func(t *testing.T) {
			// Construct a provider that reports the case model.
			provider := &testProvider{
				buildFn: func(_ context.Context, _ *tsaiclient.Config, _ *tsaiclient.Request) (*http.Request, error) {
					return validHTTPReq, nil
				},
				parseFn: func(_ int, body []byte) (tsaiclient.Result, error) {
					return tsaiclient.Result{Content: string(body), Model: tt.model}, nil
				},
			}
			// Create a client with the stub provider.
			client, err := tsaiclient.NewClient(validCfg, provider)
			// Fail the test if creating the client fails.
			if err != nil {
				t.Fatal(err)
			}
			// Install the test HTTP seam returning a valid envelope body.
			restore := tsaiclient.SetHTTPDo(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"findings":["a"],"confidence":0.5}`)),
				}, nil
			})
			// Restore the previous HTTP execution function when the subtest ends.
			t.Cleanup(restore)
			// Execute CompleteJSON under test.
			got, err := client.CompleteJSON(context.Background(), validReq)
			// Fail the test if an unexpected error was returned.
			if err != nil {
				t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "CompleteJSON", Err: err}))
			}
			// Verify the reported model matches the expectation.
			if got.Model != tt.wantModel {
				t.Errorf("CompleteJSON model = %q, want %q", got.Model, tt.wantModel)
			}
		})
	}
}
