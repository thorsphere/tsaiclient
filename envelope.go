// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package tsaiclient

// Import packages.
import (
	"context"       // Import the context package for request cancellation.
	"encoding/json" // Import the json package for decoding envelope JSON.
	"strings"       // Import the strings package for code fence stripping.
	"time"          // Import the time package for measuring completion duration.

	"github.com/thorsphere/tserr" // Import the tserr package for error handling.
)

// Envelope is the standard response contract for structured completions: the
// model delivers its findings first, then reports its confidence. The zero
// value has nil findings and zero confidence. Use a non-nil empty findings
// slice to marshal a valid reply with no findings.
type Envelope struct {
	Findings   []string `json:"findings"`   // The deliverables produced for the prompt.
	Confidence float64  `json:"confidence"` // The model's self-reported confidence; the scale is defined by the consumer's prompt contract.
}

// JSONResult holds a decoded envelope alongside the underlying completion
// metadata. Its Envelope is usable only when CompleteJSON returns no error.
type JSONResult struct {
	Envelope        Envelope      // The decoded structured response.
	Model           string        // The identifier of the model that actually served the call, as reported by the provider; empty when the provider reported none.
	ReasoningEffort string        // The configured effort for the request; empty when unset. It does not indicate what the provider used.
	Truncated       bool          // True when generation hit the token limit (the JSON may be incomplete).
	Usage           Usage         // Token counts and cost for logging/metering.
	Elapsed         time.Duration // The time spent in Complete, excluding envelope decoding, even when Complete fails.
}

// CompleteJSON returns the completion of req with its response content
// decoded into the standard structured Envelope. The reply must be a JSON
// object with non-null "findings" (an array of strings) and "confidence" (a
// number). An empty array and zero confidence are valid; extra keys are
// ignored. A wrapping markdown code fence of three
// backticks (with an optional language tag such as json) is tolerated and
// stripped before decoding. A missing closing fence is tolerated if the
// payload still decodes. The prompt must state this contract explicitly
// because the library cannot enforce it at generation time; the package
// README shows a prompt template for it. CompleteJSON performs no semantic
// validation of the decoded envelope; the meaning and scale of Findings and
// Confidence are defined by the consumer's prompt contract. It returns an
// error if the receiver, ctx, or req is nil or invalid, if the completion
// fails, or if the response content does not decode as a JSON object matching
// the envelope field types; in particular, top-level null is rejected. The
// returned JSONResult carries the completion metadata in both the success
// and the error case.
func (c *Client) CompleteJSON(ctx context.Context, req *Request) (JSONResult, error) {
	// Start timing before invoking Complete so the measurement includes the entire call.
	start := time.Now()
	// Complete the request to obtain the normalized completion result.
	res, err := c.Complete(ctx, req)
	// Preserve the completion metadata and elapsed time before handling errors or decoding.
	jsonRes := JSONResult{Elapsed: time.Since(start), Model: res.Model, ReasoningEffort: res.ReasoningEffort, Truncated: res.Truncated, Usage: res.Usage}
	// Return the metadata and the error when the completion call failed.
	if err != nil {
		return jsonRes, err
	}
	// Strip a wrapping markdown code fence when the model added one.
	payload := stripCodeFences(res.Content)
	// Track missing or null fields without conflating them with an empty array or zero confidence.
	var env *struct {
		Findings   []string `json:"findings"`   // Nil when findings is omitted or null.
		Confidence *float64 `json:"confidence"` // Nil when confidence is omitted or null.
	}
	// Return the metadata and an error when the payload does not decode.
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		return jsonRes, tserr.Op(&tserr.OpArgs{Op: "decode envelope", Fn: c.provider.Name(), Err: err})
	}
	// Reject top-level null rather than returning a zero envelope as a success.
	if env == nil {
		return jsonRes, tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      "envelope",
			Value:  "null",
			Detail: "expected a JSON object",
		})
	}
	// Require an explicit findings array, even when there are no findings.
	if env.Findings == nil {
		return jsonRes, tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      "envelope findings",
			Value:  "missing or null",
			Detail: "expected an array of strings (use [] for no findings)",
		})
	}
	// Require an explicit confidence number without imposing a scale.
	if env.Confidence == nil {
		return jsonRes, tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      "envelope confidence",
			Value:  "missing or null",
			Detail: "expected a number",
		})
	}
	// Attach the decoded envelope to the result.
	jsonRes.Envelope = Envelope{Findings: env.Findings, Confidence: *env.Confidence}
	// Return the decoded result with no error to indicate success.
	return jsonRes, nil
}

// stripCodeFences returns content with surrounding whitespace and any
// wrapping markdown code fence removed. When content opens with a fence line
// of three backticks, optionally followed by a language tag such as json, the
// remaining payload is returned with a final standalone closing fence line
// removed if present. Content without an opening fence is returned trimmed.
func stripCodeFences(content string) string {
	// Trim surrounding whitespace so a leading newline cannot hide the fence.
	content = strings.TrimSpace(content)
	// Return the trimmed content when it does not open with a fence line.
	if !strings.HasPrefix(content, "```") {
		return content
	}
	// Find the end of the opening fence line.
	lineEnd := strings.IndexByte(content, '\n')
	// Use the full content as the opening line if there is no newline.
	if lineEnd == -1 {
		lineEnd = len(content)
	}
	// Keep content unchanged when the opening line has extra backticks rather than a valid tag.
	if strings.ContainsRune(content[3:lineEnd], '`') {
		return content
	}
	// Return an empty payload when there is no content after the opening line.
	if lineEnd == len(content) {
		return ""
	}
	// Keep the payload after the opening fence line.
	rest := strings.TrimSpace(content[lineEnd+1:])
	// Locate the start of the final line, or the start of rest when it has only one line.
	lastLine := strings.LastIndexByte(rest, '\n') + 1
	// Remove the final line only when it consists of the closing fence and whitespace.
	if strings.TrimSpace(rest[lastLine:]) == "```" {
		return strings.TrimSpace(rest[:lastLine])
	}
	// Return the payload unchanged when there is no closing fence line.
	return rest
}
