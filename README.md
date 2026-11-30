# tsaiclient

[![PkgGoDev](https://pkg.go.dev/badge/mod/github.com/thorsphere/tsaiclient)](https://pkg.go.dev/mod/github.com/thorsphere/tsaiclient)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/thorsphere/tsaiclient)
![GitHub release (latest by date)](https://img.shields.io/github/v/release/thorsphere/tsaiclient)
![GitHub Top Language](https://img.shields.io/github/languages/top/thorsphere/tsaiclient)
[![CodeFactor](https://www.codefactor.io/repository/github/thorsphere/tsaiclient/badge)](https://www.codefactor.io/repository/github/thorsphere/tsaiclient)
![OSS Lifecycle](https://img.shields.io/osslifecycle/thorsphere/tsaiclient)

---

Go package for unified AI provider integration. Lightweight client to easily abstract and connect services to AI providers.

`tsaiclient` gives you a single, provider-agnostic chat-completion call.
Configure a model, pick a provider, and get back a normalized result with
token usage and cost accounting. All inputs are validated up front, every
call is deadline-bounded, and responses are size-capped, so the package is
safe to expose to untrusted input.

---

## Features

- **Provider-agnostic API**: one `Client.Complete` call regardless of backend;
  providers plug in through the small `Provider` interface.
- **OpenRouter provider included**: full support for the OpenRouter Chat
  Completions API, including app attribution headers
  (`HTTP-Referer`, `X-OpenRouter-Title`, `X-OpenRouter-Categories`,
  `X-OpenRouter-App-Visibility`).
- **Privacy mode**: if enabled, routes exclusively to Zero Data Retention (ZDR)
  endpoints and forbids upstream data collection/training
  (`data_collection: deny`, `zdr: true`).
- **Normalized results**: `Result` reports raw content, truncation status,
  and `Usage` with prompt/completion/reasoning/total tokens.
- **Structured envelopes**: `CompleteJSON` decodes the model reply into the
  standard `Envelope` of `findings` and `confidence`, with prompt guidance
  for enforcing the contract (see below).
- **Hardened by default**: per-call deadlines, response
  cap, strict HTTPS URL and hostname validation, and error values that redact
  credentials, query strings, and fragments.
- **Actionable errors**: provider failures come back with recovery guidance
  (e.g. "rate limited; retry later", "check that the API key is set correctly").
- **Prompt-cache affinity**: optional sticky session IDs keep related calls on
  the same upstream routing key.
- **Minimal footprint**: standard library plus the thorsphere packages
  [`tserr`](https://github.com/thorsphere/tserr) for error handling and
  [`lpstats`](https://github.com/thorsphere/lpstats) for floating-point helpers.


---

## Getting Started

Requires Go 1.27 or later.

```sh
go get github.com/thorsphere/tsaiclient
```

Set your provider API key in the environment (twelve-factor style):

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
methods:

| Builder | Description | Constraint |
|---|---|---|
| `WithModel(model)` | Model identifier passed to the provider | Non-empty |
| `WithMaxCompletionTokens(n)` | Cap on generated tokens per call | ≥ 0; `0` means no cap |
| `WithTemperature(t)` | Set sampling temperature, including an explicit `0.0` | `[0.0, 2.0]`; omitted by default when unset |
| `WithoutTemperature()` | Clear temperature so the field is omitted | The model or provider default applies |
| `WithReasoningEffort(e)` | Reasoning effort level | `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; empty omits the field |
| `WithTimeout(d)` | Per-call deadline | ≥ 0; `0` falls back to the 60s default |

### Requests — `Request`

Created with `NewRequest(prompt)`, which generates a cryptographically random
session ID. Use `WithSystemPrompt` to add a system instruction and
`WithSessionID`/`NewSessionID` to control sticky routing for prompt-cache
affinity (session IDs are ≤ 256 bytes of printable non-whitespace ASCII).

### Results — `Result` and `Usage`

`Complete` returns a `Result`:

- `Content` — the raw text returned by the model.
- `ReasoningEffort` — the level configured via `WithReasoningEffort`, or an
  empty string when unset. This records what was requested, not whether the
  provider honored it.
- `Truncated` — `true` when generation hit `MaxCompletionTokens`
  (`finish_reason == "length"`).
- `Usage` — `PromptTokens`, `CompletionTokens`, `ReasoningTokens`,
  `TotalTokens`, and `Cost` (USD; `0` when the provider reports none).

### Structured completions — `CompleteJSON` and `Envelope`

`CompleteJSON` completes the request like `Complete` and decodes the reply
into the standard structured `Envelope`:

- `Findings` — the deliverables produced for the prompt (array of strings).
- `Confidence` — the model's self-reported confidence (number). The scale is
  defined by your prompt contract; the library does not interpret it.

The returned `JSONResult` carries the `Envelope` alongside the completion
metadata (`Model`, `ReasoningEffort`, `Truncated`, and `Usage`). When the
completion succeeds but the envelope fails to decode, this metadata is still
available. A wrapping markdown code fence (` ```json ... ``` `) is stripped
before decoding; semantic validation is deliberately left to the caller.

#### Crafting the prompt

The library cannot enforce the JSON shape at generation time, so **the prompt
is the enforcement mechanism**. State the contract explicitly and include a
literal example — models follow examples far more reliably than prose
descriptions. A template:

```text
You are a code reviewer analyzing a git diff.

<...task instructions...>

Respond with ONLY a single JSON object, no prose before or after it, in
exactly this shape:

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
- On decode failure, the error is safe to feed back in a retry loop
  ("your last reply was not valid JSON; respond again with only the JSON
  object"). Check `Truncated` first: a truncated reply needs a larger
  `MaxCompletionTokens`, not a retry with identical settings.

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

Built in: `OpenRouter` (`NewOpenRouter()`), with attribution options
`WithReferer` (HTTPS URL, required when any other attribution field is set),
`WithTitle`, `WithCategories` (≤ 2 lowercase-hyphen slugs, ≤ 30 chars each),
and `WithHidden`.

### Error handling

All errors are returned as wrapped [`tserr`](https://github.com/thorsphere/tserr)
values. Provider failures carry actionable guidance (rate limits, auth,
insufficient credits, timeouts, transient outages), and mid-generation
provider errors embedded in `200 OK` bodies are detected and surfaced.

---

## Hardening notes

- `Complete` attempts each call **exactly once**; retrying transient failures
  (429, 5xx, timeouts) is the caller's responsibility.
- The `ctx` deadline bounds the whole call; the per-call timeout
  (default 60s) is layered on top and cancels in-flight requests.
- Response bodies are capped at 1 MiB; oversized bodies are rejected with a
  `TooLarge` error before being returned to the caller.
- The API key is read from `OPENROUTER_API_KEY` at request time and must remain
  server-side.

---

## Known Limitations

- **OpenRouter is the only built-in provider.** Other backends require a custom
  `Provider` implementation.
- **No streaming.** Responses are returned whole after generation completes.
- **First completion choice only.** When a provider returns multiple choices,
  only the first is used; later choices cannot replace an empty or failed first
  choice.
- **No automatic retries.** Transient failure handling is left to the caller so
  retry policy stays under application control.
- **Privacy mode has no geographic restrictions.** OpenRouter does not support
  region-locked (e.g. EU-only) routing; privacy mode covers ZDR endpoints and
  data-collection denial only.
- **Non-streaming reasoning models** may consume `MaxCompletionTokens` on
  reasoning before emitting content; this is reported as an error rather than
  an empty result.

---

## Documentation & Resources

- [Go Package Documentation](https://pkg.go.dev/github.com/thorsphere/tsaiclient): Complete API reference
- [Open Source Insights](https://deps.dev/go/github.com%2Fthorsphere%2Ftsaiclient): Dependency analysis

---

## ⚖️ License & Commercial Usage

Copyright (c) 2026 thorsphere. All rights reserved.

This project is licensed under the **Functional Source License v1.1 (FSL-1.1-ALv2)**. 

* The use, modification, and redistribution of this Go package is completely free for private, educational, non-commercial, and internal purposes. 
* If you are a company or institution looking to use this package in a commercial product, service, or business environment, you must secure a commercial license.
* Each version of this software automatically converts to the fully open-source Apache License, Version 2.0 on the second anniversary of its release.

For full details, please see the [LICENSE](LICENSE.md) file.

### 💼 Commercial Licensing & Inquiries

To purchase a commercial license or discuss support options, please reach out directly:

* 📩 **Contact:** business at thorsphere dot com
* 💬 **Response Time:** Usually within a couple of business days.

*Please include your company name and a brief overview of your use case so I can provide the right licensing details.*
