# Engineering & AI Collaboration Guidelines

This repository is developed using AI-assisted engineering with strict human oversight. A high bar for stability, extensive test coverage, and code hardening is maintained.

---

## 🎯 Architecture & Intent

`github.com/thorsphere/tsaiclient` is a library-only Go module for non-streaming
AI chat completions. It normalizes generated content, token usage, and cost,
and can decode structured replies. OpenRouter is the only built-in provider;
callers can implement `Provider` for other backends. See the package comment
in [`client.go`](client.go) and the usage examples in [`README.md`](README.md).

| File | Responsibility |
| --- | --- |
| [`client.go`](client.go) | Completion API, deadline-bounded outbound HTTP, response size limits, and normalized results. |
| [`config.go`](config.go) | Client settings, defaults, and validation. |
| [`request.go`](request.go) | Prompts, request validation, and session IDs. |
| [`provider.go`](provider.go) | Provider contract, shared HTTPS and hostname validation, and HTTP status guidance. |
| [`provider_or.go`](provider_or.go) | OpenRouter credentials, request construction, privacy routing, and response parsing. |
| [`envelope.go`](envelope.go) | Structured completion decoding and result metadata. |
| [`export_test.go`](export_test.go), [`helpers_test.go`](helpers_test.go) | Test-only access to internals, HTTP seam, and shared provider stub. |

- **Dependencies:** Prefer the Go standard library and existing thorsphere
  packages; keep new dependencies to a minimum.
- **Configuration:** Callers configure the library through Go APIs. The built-in
  OpenRouter provider reads `OPENROUTER_API_KEY` from the environment.

## 🤖 AI Agent Instructions
When generating code, refactoring, or planning tasks, you MUST adhere to these technical constraints:

### 1. Component Boundaries
Keep the root package component-agnostic: no HTTP server wiring and no imports
from `cmd/`. There are no binaries today. If adding one, put each executable
in its own `cmd/<name>/` directory with one `main` package. Configure binaries
through environment variables and apply only the rules for their component type.

**a) Cloud Run service**
- **Port Binding:** The HTTP server MUST read and bind to the `$PORT` environment variable.
- **Health Checks:** The server MUST answer HTTP requests on `$PORT` (Cloud Run container health checks).
- **Statelessness:** No local file persistence. All state is per-request or
  delegated to managed GCP services.
- **Graceful Shutdown:** On SIGTERM (instance shutdown), stop accepting new
  requests and drain in-flight work before exiting.
- **Secrets:** Third-party API keys (e.g. `SERVICE_API_KEY`) are injected
  via environment variables and MUST remain server-side.

**b) CLI helper**
- **Interactive:** Runs on a developer machine with a TTY, opens `$EDITOR` for user-edited input, and shells out to local binaries when the workflow requires it (e.g. `git`).
- **No HTTP server:** NEVER bind a port or add an HTTP server to the CLI —
  outbound API calls only.
- **Statelessness:** No config files, caches, or local persistence;
  configuration comes exclusively from environment variables.
- **Service client:** Once the Cloud Run service exists, the CLI calls it
  over its HTTP API instead of talking to third-party APIs directly.

### 2. Quality & Hardening Standards
- **Testing:** Add table-driven unit tests for every new feature or package
  function, and regression cases for bug fixes. Target >85% coverage.
  Use `tserr.NilFailed`, `tserr.NilExpected`, or `tserr.Empty` as appropriate
  for error assertions, `tserr.EqualStr` for string mismatches, and `t.Errorf`
  for composite values.
- **Error Handling:** Explicit, idiomatic Go error handling. Do not panic. Wrap errors contextually where appropriate. Use the `tserr` package for error handling.
- **Code Formatting:** Use `gofmt` to format Go code.
- **Logging (future binaries):** Cloud Run services use structured JSON on
  stdout via `tslog`. CLIs use human-readable output and `tslog` for diagnostics.

### 3. Coding Style (match the existing codebase exactly)
- **File header:** Start every `.go` file with the thorsphere copyright notice
  and `SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0`. Follow the
  header in [`client.go`](client.go), including its reference to `LICENSE.md`.
- **Imports:** Precede the import block with `// Import packages` and annotate
  every import inline, e.g. `"strings" // Import the strings package for string manipulation.`
- **Comments:** Doc comment on every declaration — functions (exported
  and unexported), types, and package-level vars/consts. Narrate defensive
  steps inline: `// If the user cancels, return an error.`,
  `// Return no error to indicate success.`
- **Atomic lines:** Comment every code line that carries behavior of its
  own (a call, assignment, branch, or return). Scaffolding lines (braces,
  bare closures) may go without; const-block members each carry their own
  trailing comment.
- **Structs:** Doc comment above every struct declaration, and a purpose
  comment appended to every field line, e.g.
  `Model string // The model identifier for the request.`
- **Consts, vars, and types:** Doc comments open with a complete sentence
  naming the symbol. A type's doc comment states what each instance
  represents or provides; document the zero value's meaning when it is
  not obvious. Grouped consts or vars carry one doc comment for the
  group plus a short end-of-line comment per member; ungrouped
  declarations carry a full doc comment. Typed constants may lean on the
  type's doc comment instead of a group comment. Vars follow the const
  conventions.
- **Function doc comments:** Begin with the function name and state the
  contract, not the implementation: what the function returns, or — for
  functions called for side effects — what it does. Refer to named
  parameters and results directly by name, without backquotes. Name
  results in the signature only when the comment must distinguish
  multiple results; otherwise omit them. Use idiomatic openers:
  "returns" for value-plus-error functions, "reports whether" for
  booleans. A comment that merely restates the function name or narrates
  implementation steps does not satisfy this rule — narration belongs on
  the atomic lines inside the body.
- **Errors:** Check every returned error. Never panic. Wrap with the
  appropriate `tserr` constructor.
- **Tests:** Use the external `tsaiclient_test` package and expose internals
  only as needed through `export_test.go`. Unit tests must not depend on
  external binaries, remote services, or ambient environment settings. Isolate
  HTTP, subprocess, and filesystem calls behind package-level function seams.
  Swap seams through `Set<Name>` helpers in `export_test.go` and register the
  restore function with `t.Cleanup`, as with `SetHTTPDo`. Use `t.Setenv` for
  environment settings. Do not use `t.Parallel()` in tests that alter
  process-wide state or under a parallel ancestor.

### 4. Local Checks
- Use a Go toolchain that meets the minimum declared in [`go.mod`](go.mod).
- For Go changes, run `go build ./...`, `go test ./...`, and `go vet ./...`.
- Run `gofmt -l .`; it must print nothing. Check coverage with `go test -cover ./...`.

### 5. Changes and Commits
- Prefer compatibility for exported signatures and observable behavior. In AI-assisted reviews, recommend intentional breaking changes when the benefit justifies the migration cost. Clearly label each as a breaking change in the review response, explain why it is worth making, and state what consumers must do to migrate.
- Update affected definitions, tests, fixtures, Go documentation, and
  [README examples](README.md) together.
- Commits in this repository follow strict Conventional Commits:
  `<type>(<scope>)[!]: <imperative description>` with a mandatory scope,
  a header of at most 72 characters, a description of at least 3 characters,
  a body wrapped at 72 characters explaining what changed and why, and a
  `BREAKING CHANGE:` footer when consumers must adapt.
- When a format or contract is defined in multiple coupled places, a change MUST be
  applied to all of them in the same commit, never one side alone.

### 6. Deliberate Design Decisions — do NOT "fix" these
- **Hostname validation is strict but internal-friendly:** `validHostname`
  accepts IP literals (with optional zone identifiers) and DNS names of
  labels matching [A-Za-z0-9_-] with no leading or trailing hyphen, an
  optional single trailing dot, and the DNS length limits. Underscores are
  deliberate: internal proxy and container DNS names use them. The check is
  a fail-fast guard against operator typos and injected URL settings, not a
  security boundary. Do not tighten
  it to RFC 1123 (rejects internal names) and do not loosen it to a
  non-empty check (reopens the `https://::1/` and `%3A` port-smuggle bugs).
  If a URL setting ever becomes user-supplied, add a host allowlist; do not
  rely on this check for that threat. A zone identifier is accepted only directly after an IPv6 literal and only with a non-empty name; `fe80::1%`, `192.0.2.1%eth0`, and `%eth0::1` are
  rejected. Do not loosen this: the zone suffix previously masked the address
  from validation.

---

## 🛠️ Human Review & Hardening Process
AI-generated code requires human review, hardening, and optimization before
submission. This is the internal review process; see
[`CONTRIBUTING.md`](CONTRIBUTING.md) for external contribution policy.
