# tsaiclient

[![PkgGoDev](https://pkg.go.dev/badge/mod/github.com/thorsphere/tsaiclient)](https://pkg.go.dev/mod/github.com/thorsphere/tsaiclient)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/thorsphere/tsaiclient)
![GitHub release (latest by date)](https://img.shields.io/github/v/release/thorsphere/tsaiclient)
![GitHub Top Language](https://img.shields.io/github/languages/top/thorsphere/tsaiclient)
[![CodeFactor](https://www.codefactor.io/repository/github/thorsphere/tsaiclient/badge)](https://www.codefactor.io/repository/github/thorsphere/tsaiclient)
![OSS Lifecycle](https://img.shields.io/osslifecycle/thorsphere/tsaiclient)

---

`tsaiclient` is a Go library for non-streaming chat completions. It includes
an OpenRouter backend and returns generated text, token usage, and reported
cost through a common API. Use `CompleteJSON` to decode structured replies.

---

## Features

- **Provider-agnostic API**: one `Client.Complete` call regardless of backend;
  providers plug in through the small `Provider` interface.
- **OpenRouter provider included**: non-streaming text completions with
  optional app attribution headers
  (`HTTP-Referer`, `X-OpenRouter-Title`, `X-OpenRouter-Categories`,
  `X-OpenRouter-App-Visibility`).
- **Privacy mode**: requests Zero Data Retention (ZDR) routing and denies
  upstream data collection
  (`data_collection: deny`, `zdr: true`).
- **Normalized results**: `Result` reports raw content, truncation status,
  and `Usage` with prompt/completion/reasoning/total tokens.
- **Structured envelopes**: `CompleteJSON` decodes the model reply into the
  standard `Envelope` of `findings` and `confidence`, with prompt guidance
  for enforcing the contract (see below).
- **HTTP safeguards**: deadlines for outbound requests and response reads,
  a 1 MiB response body cap, and HTTPS validation for OpenRouter attribution URLs.
- **Actionable errors**: provider failures come back with recovery guidance
  (e.g. "rate limited; retry later", "check that the API key is set correctly").
- **Prompt-cache affinity**: reuse a session ID to send the same OpenRouter
  routing key on related calls; cache hits are not guaranteed.
- **Minimal footprint**: standard library plus the thorsphere packages
  [`tserr`](https://github.com/thorsphere/tserr) for error handling and
  [`lpstats`](https://github.com/thorsphere/lpstats) for floating-point helpers.


---

## Getting Started

Requires Go 1.27 or later.

```sh
go get github.com/thorsphere/tsaiclient
```

Set `OPENROUTER_API_KEY` before constructing an OpenRouter client:

```sh
export OPENROUTER_API_KEY="..."
```

---

## Example

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/thorsphere/tsaiclient"
)

func main() {
    // Configure the model and generation defaults.
    cfg, err := tsaiclient.NewConfig("google/gemini-3.5-flash-lite")
    if err != nil {
        log.Fatal(err)
    }
    cfg.WithMaxCompletionTokens(512).
        WithReasoningEffort("medium").
        WithTimeout(30 * time.Second)

    // Configure the provider with optional app attribution.
    provider := tsaiclient.NewOpenRouter().
        WithReferer("https://example.com").
        WithTitle("Example App")

    // Optional: enable strict privacy (ZDR-only routing, no data collection).
    if err := provider.EnablePrivacy(); err != nil {
        log.Fatal(err)
    }

    // Construct the client.
    client, err := tsaiclient.NewClient(cfg, provider)
    if err != nil {
        log.Fatal(err)
    }

    // Build a request; a random session ID is generated automatically.
    req, err := tsaiclient.NewRequest("Explain twelve-factor apps in one paragraph.")
    if err != nil {
        log.Fatal(err)
    }
    req.WithSystemPrompt("You are a concise assistant.")

    // Send the completion request.
    result, err := client.Complete(context.Background(), req)
    if err != nil {
        log.Fatal(err)
    }

    fmt.Println(result.Content)
    fmt.Printf("tokens=%d cost=$%.4f truncated=%v\n",
        result.Usage.TotalTokens, result.Usage.Cost, result.Truncated)
}
```

---

## API reference

### Configuration — `Config`

Created with `NewConfig(model)` and customized through chainable builder
methods. Use `Config.Validate` to check settings explicitly. `NewClient`
validates and copies the configuration, so later edits to the original
`Config` do not affect that client.

| Builder | Description | Constraint |
|---|---|---|
| `WithModel(model)` | Model identifier passed to the provider | Non-empty |
| `WithMaxCompletionTokens(n)` | Cap on generated tokens per call | ≥ 0; `0` leaves the cap unset so provider or model limits apply |
| `WithTemperature(t)` | Set sampling temperature, including an explicit `0.0` | `[0.0, 2.0]`; omitted by default when unset |
| `WithoutTemperature()` | Clear temperature so the field is omitted | The model or provider default applies |
| `WithReasoningEffort(e)` | Reasoning effort level | `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`; empty leaves reasoning effort unset |
| `WithTimeout(d)` | Timeout for HTTP requests and response reads | ≥ 0; `0` falls back to the 60s default |

### Requests — `Request`

`NewRequest(prompt)` requires a nonblank prompt and generates a
cryptographically random session ID. Use `WithSystemPrompt` to add a system
instruction. Set your own routing key with `WithSessionID` (up to 256 bytes
of printable non-whitespace ASCII), generate a fresh one with `NewSessionID`,
or clear it with `WithSessionID("")`. Use `Request.Validate` to check a
request before sending it.

### Results — `Result` and `Usage`

`Complete` returns a `Result`:

- `Content` — the raw text returned by the model.
- `Model` — the model reported by the provider, which may differ from the
  requested model. Empty when not reported.
- `ReasoningEffort` — the level configured via `WithReasoningEffort`, or an
  empty string when unset. This records what was requested, not whether the
  provider honored it.
- `Truncated` — `true` when the provider reports a length-limited completion
  (OpenRouter uses `finish_reason == "length"`).
- `Usage` — `PromptTokens`, `CompletionTokens`, `ReasoningTokens`,
  `TotalTokens`, and `Cost` (USD; `0` when the provider reports none).

### Structured completions — `CompleteJSON` and `Envelope`

`CompleteJSON` completes the request like `Complete` and decodes the reply
into the standard structured `Envelope`:

- `Findings` — the deliverables produced for the prompt (array of strings).
- `Confidence` — the model's self-reported confidence (number). The scale is
  defined by your prompt contract; the library does not interpret it.

The returned `JSONResult` carries the `Envelope` alongside the completion
metadata (`Model`, `ReasoningEffort`, `Truncated`, and `Usage`) and `Elapsed`,
a `time.Duration` measuring the call to `Complete`, including provider
request and response handling but excluding envelope decoding. `Elapsed`
is reported even if completion or decoding fails. When the completion
succeeds but decoding fails, the other completion metadata is also available.
`CompleteJSON` expects a JSON object with both `findings` and
`confidence` present and non-null; it ignores unknown fields. Update prompts
and fixtures that omitted either field or used `null`. Send `[]` for no
findings and an explicit confidence number (`0` is accepted). If marshaling
an `Envelope` in Go, use a non-nil empty slice for `Findings` so it encodes as
`[]`, not `null`. A wrapping markdown code fence of three backticks on
separate lines is stripped before decoding. If the closing fence is missing,
a decodable payload is still accepted. Semantic validation, including the
confidence scale, is deliberately left to the caller.

#### Crafting the prompt

The library checks the JSON shape after generation. Ask for the expected
format in your prompt and include a literal example:

```text
You are a code reviewer analyzing a git diff.

<...task instructions...>

Respond with ONLY a single JSON object, no prose before or after it, in
exactly this shape. Always include both keys and never use null for either:

{"findings": ["finding text"], "confidence": 0.9}

- "findings": an array of strings, one per finding, ordered most important
  first. Return an empty array when there is nothing to report.
- "confidence": a number from 0.0 to 1.0 expressing how confident you are
  in the findings overall.
```

Rules of thumb that make the contract stick:

- **Say "ONLY a single JSON object"** — the strongest single lever against
  prose-wrapped or fence-wrapped replies (though fences are tolerated).
- **Show one literal example** of the exact output shape, including a
  realistic `confidence` value on your chosen scale.
- **Define the confidence scale** (`0.0`–`1.0`, `1`–`10`, a percentage…)
  and what it means; the library does not constrain it, so your prompt and
  your consumer code must agree.
- **Define the empty case.** If "no findings" is a valid outcome, say so and
  specify `{"findings": [], "confidence": ...}` — otherwise the model may
  apologize in prose instead of returning an envelope.
- **Keep the contract in the system prompt or at the end of the user
  prompt** — models attend to the most recent instructions.
- On decode failure, check `Truncated` first. If the reply hit a length limit,
  raise the token budget if possible or ask for a shorter reply. Otherwise,
  retry with a reminder to return only the JSON object.

### Providers — `Provider` interface

Implement `Provider` to add a backend:

```go
type Provider interface {
    Name() string
    EnablePrivacy() error
    Validate() error
    BuildHTTPRequest(ctx context.Context, cfg *Config, req *Request) (*http.Request, error)
    ParseHTTPResponse(statusCode int, body []byte) (Result, error)
}
```

`BuildHTTPRequest` receives a per-call copy of the client configuration. Use
the supplied context to honor cancellation while building the request.
`Config` and `Request` do not expose getters for their fields, so providers
outside this package must obtain any settings and prompts they need separately.
Do not pass a typed-nil provider to `NewClient`. If your provider has a nilable
receiver, make `Validate` return an error for a nil receiver.

### Built-in provider — `OpenRouter`

Create it with `NewOpenRouter()`. Attribution options are
`WithReferer` (HTTPS URL without credentials, a query, or a fragment; required
when any other attribution field is set. Use brackets around IPv6 literals),
`WithTitle`, `WithCategories` (≤ 2 lowercase-hyphen slugs, ≤ 30 chars each),
and `WithHidden`.

OpenRouter sends a configured reasoning effort as `reasoning.effort` and
omits the `reasoning` object when no effort is set. Only the first completion
choice is used; later choices do not replace a failed or empty first choice.

### Error handling

The client and its OpenRouter provider use [`tserr`](https://github.com/thorsphere/tserr)
for errors. Errors returned by custom provider hooks pass through unchanged.
OpenRouter failures can include recovery guidance and upstream error details,
including generation errors embedded in `200 OK` responses. Do not assume
upstream error text is redacted before logging it or returning it to users.

---

## Hardening notes

- `Complete` leaves retries for transient failures (429, 5xx, timeouts) to the
  caller. The underlying Go HTTP client still follows redirects by default.
- The earlier of the caller's deadline and the configured timeout (default
  60s) bounds the HTTP request and response body read. Provider hooks run
  synchronously; the client cannot interrupt a hook that ignores cancellation.
- Response bodies are capped at 1 MiB; oversized bodies are rejected with a
  `TooLarge` error before being returned to the caller.
- OpenRouter reads `OPENROUTER_API_KEY` during client construction and again
  on each call. Keep the key server-side.
- Enforce application-level limits on prompt size and request volume before
  accepting untrusted input. The response cap does not limit prompt size.

---

## Known Limitations

- **OpenRouter is the only built-in provider.** Other backends require a custom
  `Provider` implementation.
- **No streaming.** Responses are returned whole after generation completes.
- **No geographic routing controls.** The built-in provider requests ZDR and
  data-collection denial in privacy mode, but does not expose region selection
  or verify upstream handling.
- **Non-streaming reasoning models** may consume `MaxCompletionTokens` on
  reasoning before emitting content; this is reported as an error rather than
  an empty result.

---

## Documentation & Resources

- [Go Package Documentation](https://pkg.go.dev/github.com/thorsphere/tsaiclient): Complete API reference
- [Open Source Insights](https://deps.dev/go/github.com%2Fthorsphere%2Ftsaiclient): Dependency analysis

---

## ⚖️ License & Commercial Usage

Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)

This project is publicly available under the [PolyForm Noncommercial License 1.0.0](LICENSE.md) (`PolyForm-Noncommercial-1.0.0`). That license permits noncommercial purposes and certain uses by qualifying organizations. If your intended use is not permitted by the public license, contact thorsphere for a separate license.

### 💼 Commercial Licensing & Inquiries

To purchase a commercial license or discuss custom terms, please reach out directly:

- 📩 **Contact:** business at thorsphere dot com
- 💬 **Response Time:** Usually within a couple of business days.

*Please include your company name and a brief overview of your use case so I can provide the right licensing details.*
