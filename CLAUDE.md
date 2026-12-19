# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

[docs/DEVELOPER_GUIDE.md](docs/DEVELOPER_GUIDE.md) is a deeper, file-referenced map of how data
moves through the system (informers → KubeStore → RealtimeService → WebSocket/MCP/REST). Read it
when you need to trace an execution path; this file is the quick-reference.

## Code Style

Optimize for **simplicity and maintainability — write the least code that solves the problem.**
Before adding code, look for something to reuse: an existing helper, type, hook, or use case. A
smaller diff against existing abstractions beats a new parallel one.

### Comments

Write code that explains itself; do not narrate it. **Hard cap: 1.2 lines of comments per
statement** — well under that is the norm, not the target. Most statements need zero comments.

- Default to no comment. Add one only when the code cannot be made clear on its own (a non-obvious
  "why", a gotcha, an external constraint).
- Never restate what the code already says, label obvious blocks, or add ceremony like
  `// Build the X`, `// Loop over Y`, `// Return the result`.
- Prefer a clear name or a small refactor over a comment.
- **If a comment has to be long to explain behavior, write a test that pins that behavior instead** —
  the test is the durable explanation. Comments drift; tests fail when reality changes.
- When editing existing code, delete redundant comments you come across.

### Testing

**All new code ships with tests.** A change without test coverage is incomplete.

- Backend: `testify` for example-based tests; `pgregory.net/rapid` property tests for pure logic
  with an invariant (see Property-Based Testing below). Mocks via `mockery` (see Testing & Mocks).
- Frontend: `vitest`.
- When fixing a bug, add the failing test first.

## Project Overview

**Phi** is a Kubernetes GitOps dashboard/control plane for FluxCD, inspired by ArgoCD. It provides
real-time visualization and management of FluxCD resources in a Kubernetes cluster, plus an MCP
server exposing the same use cases to AI agents. Personal work-in-progress, not yet production-ready.

## Commands

### Backend (Go)

```bash
# From repo root
make prepare-be          # tidy & download go deps
make build-be            # compile binary (linux/amd64, CGO_ENABLED=0)
make test-be             # run all Go tests (CGO_ENABLED=0)
make test-be-coverage    # tests with HTML coverage report
make backend-mocks       # regenerate mocks with mockery (run inside `nix develop`)
make mutation-be         # gremlins mutation testing over pure-logic packages
make swagger             # regenerate OpenAPI docs into backend/docs
```

`make run-be` runs `cd backend/cmd/phi && go run -tags localdev . $(ARGS)`. The `localdev` tag
skips the prod `//go:embed` of the built frontend; a plain `go run cmd/phi/main.go` won't compile
until `make build-fe` has produced `backend/internal/api/http/frontend/`. Note `go test ./...`
also fails on the embed unless the frontend is built — `make test-be` works because the embed lives
behind a non-test build tag, but a bare `go test` against the prod static controller will not.

Backend configuration:

- `-port` flag — server port (default 8080)
- `PHI_LOG_LEVEL` env — debug/info/warn/error/fatal (default info)
- `-log-json` flag — enable JSON logging
- `PHI_DEV=true` env — dev mode (out-of-cluster, development logging); unset uses in-cluster config
- `PHI_KUBE_CONFIG_PATH` env — kubeconfig path (only read when `PHI_DEV=true`)
- `PHI_ALLOWED_ORIGIN` env — extra browser origin allowed for REST and WebSocket (default same-origin);
  set it to `http://localhost:5173` when using the Vite dev server
- `PHI_KUBE_QPS` / `PHI_KUBE_BURST` env — kube client QPS/Burst (default 1000 each)
- `PHI_PROMETHEUS_URL` env — Prometheus-compatible base URL (default: discovered from cluster Services)
- `PHI_PROMETHEUS_ENABLED` env — `false` disables the Prometheus integration (default enabled)

All of them are read and validated once in `backend/internal/config`; an invalid value stops startup.

### Frontend (React)

```bash
cd web
yarn dev       # dev server on port 5173
yarn build     # production build (tsc -b && vite build)
yarn lint      # eslint (flat config in web/eslint.config.js)
yarn format    # prettier --write src (format:check for CI-style verification)
yarn test      # vitest (run once); yarn test:watch for watch mode
```

A `PostToolUse` hook (`.claude/hooks/format-edit.sh`) auto-runs prettier + `eslint --fix` on every
edited `web/**/*.{ts,tsx}` file and `go vet` on every edited `backend/**/*.go` package — so edits
are formatted/vetted incrementally; there's no need to mass-reformat.

`make test-fe`, `make deps-fe`, and `make build-fe` are the Makefile equivalents. The frontend reads
`web/.env` (all vars optional, fall back to the serving origin — see `web/src/core/shared/env.ts`):

- `VITE_URL` — backend HTTP base URL (e.g. `http://localhost:8080`)
- `VITE_WS` — WebSocket URL (e.g. `ws://localhost:8080/ws`)
- `VITE_VERSION` — build version label (`make build-fe` sets this)

### Full Build

```bash
make build     # deps + build frontend (embedded into backend) + build backend
make test      # test-be + test-fe
```

### Documentation Screenshots

`docs/*.png` (except `mcp.png`) are regenerated deterministically against fully mocked API/WS data —
no cluster or backend needed. Run `nix develop -c docs/screenshots/run.sh`. The scene lives in
`docs/screenshots/mockData.mjs`; routing/viewport/waits in `shoot.mjs`. Leave `mcp.png` untouched.

### VSCode

The `.vscode/launch.json` "Local Dev Suite" compound config launches the backend debugger, frontend
dev server, and a browser simultaneously.

## Architecture

### Backend — Clean Architecture

```text
api/http, api/ws, api/mcp → Controllers (HTTP, WebSocket, and MCP-server tools)
core/*/usecases           → Use cases (business logic orchestration)
core/kubernetes           → Domain models & KubeService/KubeStore/FluxService
core/metrics              → MetricsService + Prometheus-backed metrics domain
core/realtime             → RealtimeService abstraction over the WS broadcaster
core/logging, core/shared → cross-cutting logging and shared primitives
infrastructure/           → client-go wrapper, WebSocket server, Prometheus client
```

**Key types:**

- `Resource` ([backend/internal/core/kubernetes/type.go](backend/internal/core/kubernetes/type.go)) —
  central domain entity for any K8s object; carries metadata, conditions, parent/child UIDs, and
  flux-specific fields. Metadata is modeled as explicit typed fields per kind **by design** — do not
  propose a generic metadata bag.
- `KubeStore` — in-memory cache of all cluster resources; parent/child refs are indexed here, and
  informers can deliver children before parents (order-independence matters when mutating refs).
- `RealtimeService` (impl `WebSocketManagerImpl` in `infrastructure/websockets`) — broadcasts
  resource changes and events to all clients; metrics and logs go only to the client that subscribed.

Ownership/dependency tree assembly is **not** a backend service — it happens in the frontend MobX
store and in the MCP `get_tree` tool.

**Dependency injection:** Uber `fx` wires all components; see `cmd/phi/main.go`.

### Frontend — React + DI

```text
ui/views, ui/components  → React components
core/*/usecases          → Orchestrate data fetching and state
core/*/services          → HTTP (native fetch), WebSocket, state management
core/fluxTree/stores     → MobX observable stores
```

Frontend domains mirror the backend: `fluxTree`, `resource`, `metrics`, `network`, `trivy`,
`realtime`.

**Key libraries:**

- `Inversify` — DI container, configured in `web/src/core/shared/inversify.config.ts`
- `MobX` — reactive state (ObservableStore pattern)
- `React Flow` — node graph for dependency tree visualization
- `Hero UI` + Tailwind CSS — component library and styling

### Data Flow

1. User action triggers a use case in the frontend.
2. Use case calls a service → HTTP request to backend `/api/*`.
3. Backend controller delegates to a use case → queries `KubeService` → returns resources.
4. Resources are cached in `KubeStore` and returned to frontend → stored in MobX store → re-render.
5. A background `WatchResourcesUseCase` streams K8s watch events; changes are broadcast over
   WebSocket to all connected frontend clients, which update the MobX store reactively.

### Testing & Mocks

- `mockery` v3 (testify template); checked-in mocks tests import live in
  `backend/internal/testing/testdata/` (imported as
  `github.com/timp4w/phi/internal/testing/testdata`). Generation is driven by
  `backend/.mockery.yaml`, which lists the mocked interfaces and pins output to package `mocks`.
- Regenerate with `make backend-mocks` from inside `nix develop`. The target runs `CGO_ENABLED=0`
  to avoid a cgo type-check artifact in the `net` package; nixpkgs `go-mockery` is built with Go
  1.27 so it parses the module's `go 1.27` directive natively.
- Mocked interfaces: `FluxService`, `KubeService`, `KubeStore`, `MetricsService`,
  `PatchableResource`, `RealtimeService`, `UseCase`.
- Tests use `testify` assertions.

### Property-Based Testing

- Pure, deterministic logic is covered by property tests using `pgregory.net/rapid`, living in
  `*_property_test.go` alongside the example-based tests. They run as part of `make test-be`.
- Covered today: ref parse/format roundtrip (`ref_property_test.go`), PromQL matcher order/dedup
  invariance, escaping, and range clamping (`promql_property_test.go`), metrics aggregation algebra
  (`aggregate_property_test.go`), and `Resource.Clone` deep-copy independence (`type_property_test.go`).
- Prefer a property when the function has an invariant (roundtrip, idempotence, order-independence,
  bounds, conservation) rather than enumerable cases. Use `rapid.StringMatching`/`rapid.Custom`
  generators; keep regex generators tight so shrinking stays useful.

### Mutation Testing

- `make mutation-be` runs [gremlins](https://gremlins.dev) over the property/unit-tested packages
  (`MUTATION_PKGS` overrides the scope). Config in `backend/.gremlins.yaml`.
- gremlins is in the `nix develop` shell (built from source in `flake.nix`; not in nixpkgs).
  Outside Nix: `go install github.com/go-gremlins/gremlins/cmd/gremlins@latest`.
- Suites are sub-second, so the baseline measurement is tiny; `.gremlins.yaml` sets a high
  `timeout-coefficient` to stop mutants being misreported as `TIMED OUT`. Surviving (`LIVED`)
  mutants in tested functions are real test gaps; `NOT COVERED` flags untested code.

### Nix Dev Environment

`flake.nix` provides go, yarn, gnumake, go-mockery (v3), gremlins, and chromium + nodejs
(for screenshots).
Run `nix develop` for an isolated shell.
