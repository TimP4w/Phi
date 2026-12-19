# Phi — Developer Guide

> A working developer's map of how Phi is put together and how data moves through it.
> Reconstructed from a static analysis of the codebase (codegraph index: 334 files,
> 4,720 symbols, 13,494 edges). File references are clickable.

Phi is a **Kubernetes GitOps dashboard / control plane for FluxCD** — think ArgoCD,
but focused on visualizing and operating Flux resources in real time. A Go backend
watches the cluster and streams changes; a React frontend renders the Flux ownership
tree, network topology, metrics, and security findings. The same backend also exposes
an **MCP server**, so an AI agent can inspect and operate the cluster through the exact
same use cases the UI uses.

---

## 1. The big picture

```
                          Kubernetes API (dynamic, all CRDs)
                                      │  informers (watch add/update/delete)
                                      ▼
   ┌──────────────────────────────────────────────────────────────────────┐
   │ BACKEND (Go, clean architecture, wired by uber/fx)                     │
   │                                                                        │
   │  infrastructure/kubernetes ──► maps unstructured → Resource            │
   │            │                                                           │
   │            ▼                                                           │
   │   KubeStore (in-memory cache of every cluster Resource)                │
   │            │                                                           │
   │   WatchResources / WatchEvents: Broadcast (all clients)                 │
   │   WatchMetrics / WatchLogs: SendMessage (subscribed client)            │
   │            ▼                                                           │
   │   RealtimeService ──► WebSocket broadcaster                            │
   └───────┬───────────────────────────────────────────┬──────────────────┘
           │ REST /api/*  +  /ws  +  /mcp               │
           ▼                                            ▼
   ┌─────────────────────────────┐          ┌──────────────────────────────┐
   │ FRONTEND (React + MobX + DI)│          │ MCP client (AI agent)         │
   │  WebSocket ► HandleWsMessage│          │  list_resources / get_tree /  │
   │    ► FluxTreeStore          │          │  diagnose_resource / ...      │
   │  buildTree ► React Flow     │          └──────────────────────────────┘
   └─────────────────────────────┘
```

Three things to internalize up front:

1. **The backend never builds the ownership tree.** It keeps a *flat* set of `Resource`
   objects, each carrying its own parent UID(s). The tree is assembled on the
   consumer side — in the frontend MobX store ([buildTree.ts](../web/src/core/fluxTree/buildTree.ts))
   and independently in the MCP `get_tree` tool.
2. **State flows one way and pushes.** The frontend does *not* poll. On connect it
   receives a full snapshot, then incremental patches over WebSocket forever after.
3. **Both layers mirror the same domain decomposition** (`fluxTree`, `resource`,
   `metrics`, `network`, `trivy`, `realtime`) and both use a Use Case pattern + DI,
   so once you learn one side the other reads the same way.

---

## 2. Backend

### 2.1 Layering (clean architecture)

```
api/http, api/ws, api/mcp   Controllers — translate transport ⇄ use cases
core/*/usecases             Business logic orchestration (one struct per action)
core/kubernetes             Domain: Resource, KubeService, KubeStore, FluxService
core/metrics                MetricsService domain + Prometheus-backed metrics
core/realtime               RealtimeService abstraction over the WS broadcaster
infrastructure/             client-go wrapper, WebSocket server, Prometheus client
```

The dependency rule points inward: `infrastructure` and `api` depend on `core`; `core`
depends on nothing outward. Interfaces live in `core` (e.g.
[kubeService.go](../backend/internal/core/kubernetes/kubeService.go),
[fluxService.go](../backend/internal/core/kubernetes/fluxService.go),
[realtimeService.go](../backend/internal/core/realtime/realtimeService.go)); implementations that
touch external systems (`KubeService`, `RealtimeService`, `MetricsService`) live in
`infrastructure`, while `FluxServiceImpl` and `KubeStoreImpl` are pure domain code in
`core/kubernetes`.

### 2.2 Composition root — `main.go`

Everything is wired with **uber/fx** in [main.go](../backend/cmd/phi/main.go). The flow:

- `fx.Provide(...)` registers every service and use case constructor.
  The `UseCases` struct is an `fx.In` bundle that pulls all use cases into one place.
- `registerApp` is the single
  `fx.Invoke`. It does three things:
  1. `initBackgroundTasks` — fires
     `WatchResources` and `WatchEvents` so informers start and the store fills.
     `WatchMetrics` starts lazily/elsewhere; resource + event watchers are the
     boot-critical pair.
  2. `createRouter` — chi router with
     `Logger`, `Recoverer`, and `corsMiddleware`
     ([main.go](../backend/cmd/phi/main.go); cross-origin requests are refused unless
     `PHI_ALLOWED_ORIGIN` is set).
  3. `registerServerLifecycle` — binds
     `http.Server` start/stop to the fx lifecycle (10s header, 15s read, 30s write and
     60s idle timeouts; REST handlers get 15s via `apiTimeout`, and `/mcp` is exempt from the
     write timeout because it streams).

**Routes** (registered in `registerAPIRoutes`, [main.go](../backend/cmd/phi/main.go)):

| Path | Handler | Purpose |
|------|---------|---------|
| `GET  /ws` | [realtimeController.go](../backend/internal/api/http/realtimeController.go) | WebSocket upgrade |
| `GET  /api/resource/{id}/describe` | resourceController | Full YAML of a resource |
| `PATCH /api/resource/{id}/reconcile` | resourceController | Trigger Flux reconcile |
| `PATCH /api/resource/{id}/suspend` | resourceController | Suspend Flux resource |
| `PATCH /api/resource/{id}/resume`   | resourceController | Resume Flux resource |
| `GET  /api/events` | resourceController | Recent cluster events |
| `GET  /api/trivy/findings/{id}` | resourceController | Trivy vuln findings |
| `/swagger/*` | http-swagger | OpenAPI UI |
| `/mcp` | [server.go](../backend/internal/api/mcp/server.go) | MCP server mount |
| `/`, `/assets/*` | staticController | Embedded frontend (prod only) |

> Note the controllers list ([resourceController.go](../backend/internal/api/http/resourceController.go))
> is **read + Flux mutations only**. There is no generic "list resources" REST
> endpoint — the frontend gets its resource data over the WebSocket, not REST.

The static controller has two build-tagged implementations: `staticController_dev.go`
is a no-op (Vite serves the UI in dev), while `staticController_prod.go` serves the
frontend via `//go:embed`. This is why a plain `go run` won't compile until the
frontend has been built — use `make run-be` (which passes `-tags localdev`).

### 2.3 The domain core: `Resource`, `KubeStore`, `KubeService`, `FluxService`

**`Resource`** ([type.go](../backend/internal/core/kubernetes/type.go)) is *the*
central entity — the most-referenced symbol in the codebase (140+ call sites). One
struct represents any Kubernetes object: metadata, conditions, parent/child UIDs, and
Flux-specific fields. Per-kind typed fields are intentional (not a generic metadata
bag). Resources carry their own parent UIDs — this is what lets consumers assemble the
ownership graph without backend help.

**`KubeStore`** ([kubeStore.go](../backend/internal/core/kubernetes/kubeStore.go),
impl [kubeStoreImpl.go](../backend/internal/core/kubernetes/kubeStoreImpl.go)) is the
**in-memory cache of every resource** in the cluster, keyed by UID. It is concurrency-
safe (see [kubeStoreConcurrency_test.go](../backend/internal/core/kubernetes/kubeStoreConcurrency_test.go))
because informer callbacks mutate it from multiple goroutines. Key methods:
`UpdateResource`, `RemoveResource`, `GetResourceByUID`, `GetResources`,
`FindChildrenResourcesByRef`.

**`KubeService`** ([kubeService.go](../backend/internal/core/kubernetes/kubeService.go),
impl [kubeServiceImpl.go](../backend/internal/infrastructure/kubernetes/kubeServiceImpl.go))
is the client-go wrapper. The important entry points:

- `DiscoverApis` ([kubeServiceImpl.go](../backend/internal/infrastructure/kubernetes/kubeServiceImpl.go))
  — discovers every API resource type in the cluster (built-ins + CRDs).
- `WatchResources(apis, onAdd, onUpdate, onDelete)` — spins up a **dynamic informer
  per discovered type**; the initial informer sync is what populates the store.

The mapping from raw `unstructured.Unstructured` to the domain `Resource` lives in
[mapper.go](../backend/internal/infrastructure/kubernetes/mapper.go) (62 symbols — the
heaviest file in this layer), with kind-specific handling registered through
[registry.go](../backend/internal/infrastructure/kubernetes/registry.go) and resource
classification (is-it-Flux, status derivation) in
[classification.go](../backend/internal/core/kubernetes/classification.go). Vendor-specific
enrichment lives alongside: [traefik.go](../backend/internal/infrastructure/kubernetes/traefik.go)
(ingress routes), [longhorn.go](../backend/internal/infrastructure/kubernetes/longhorn.go) +
[csi.go](../backend/internal/infrastructure/kubernetes/csi.go) (storage),
[trivy.go](../backend/internal/infrastructure/kubernetes/trivy.go) (security reports).

**`FluxService`** ([fluxServiceImpl.go](../backend/internal/core/kubernetes/fluxServiceImpl.go))
performs the GitOps mutations — reconcile (annotate to trigger), suspend, resume —
used by the corresponding use cases and the MCP tools.

### 2.4 Realtime: how a change becomes a pushed message

This is the heart of the system. Trace it through
[watchResourcesUseCase.go](../backend/internal/core/kubernetes/usecases/watchResourcesUseCase.go):

1. `Execute`
   calls `DiscoverApis()` then `WatchResources(...)`, registering three callbacks.
2. On an informer event the use case updates the store and broadcasts a patch:
   - **add**:
     `kubeStore.UpdateResource` → `broadcastPatch(PatchOpUpsert, ...)`.
   - **update**:
     **short-circuits if `newEl.IsDeepEqual(oldEl)`** — this filters the noisy
     resync/no-op events informers emit, so the WebSocket only carries real changes.
   - **delete**:
     verifies existence, logs orphaned children, removes, then broadcasts
     `PatchOpDelete`.
3. `broadcastPatch`
   wraps the resource in a `Message{Type: RESOURCE_PATCH, ...}` and hands it to
   `realtimeService.Broadcast`.

`RealtimeService` ([realtimeService.go](../backend/internal/core/realtime/realtimeService.go))
is the core-layer interface; the implementation is `WebSocketManagerImpl` in
[websocket.go](../backend/internal/infrastructure/websockets/websocket.go). It fans the
message out to all connected clients. Message types and patch ops are constants in
[realtime/const.go](../backend/internal/core/realtime/const.go) (`RESOURCE_SYNC`,
`RESOURCE_PATCH`, `LOG`, `EVENT`, `METRICS_*`).

**The connect handshake** is the clever bit. `UpgradeConnectionUseCase`
([upgradeConnectionUseCase.go](../backend/internal/core/realtime/usecases/upgradeConnectionUseCase.go))
registers a global on-connect listener at construction time. When *any* client
connects, it pulls the full `KubeStore` snapshot and sends that one client a
`RESOURCE_SYNC` message.
Broadcasts to that client are held back until the snapshot is queued, so it cannot
overwrite a newer patch.
**This replaces an initial HTTP fetch** — a fresh browser tab gets the entire cluster
state as its first WebSocket frame, then lives on patches.

`WatchEventsUseCase` broadcasts `EVENT` messages the same way. The other producers answer a
subscription, so they use `SendMessage` to reach only the client that asked:
- `WatchMetricsUseCase` ([watchMetricsUseCase.go](../backend/internal/core/metrics/usecases/watchMetricsUseCase.go))
  → periodic `METRICS_CURRENT` / `METRICS_STORAGE` / `METRICS_RESOURCE` /
  `METRICS_NODES` / `METRICS_STATUS` snapshots, sourced from Prometheus.
- `WatchLogsUseCase` (driven on demand by a WS request, see §2.5) → `LOG` messages.

### 2.5 WebSocket controllers (client → server requests)

The `/ws` endpoint is bidirectional. Beyond receiving broadcasts, clients send typed
request messages handled by the WS controllers:

- [resourceWsController.go](../backend/internal/api/ws/resourceWsController.go) —
  `START_WATCH_LOGS` / `STOP_WATCH_LOGS`, wiring a pod's log stream to that client via
  `WatchLogsUseCase`.
- [metricsWsController.go](../backend/internal/api/ws/metricsWsController.go) — metrics
  watch lifecycle.

### 2.6 Metrics (Prometheus)

The metrics domain ([core/metrics](../backend/internal/core/metrics)) is backed by a
Prometheus client in [infrastructure/prometheus](../backend/internal/infrastructure/prometheus).
A `locator` ([locator.go](../backend/internal/infrastructure/prometheus/locator.go))
resolves the Prometheus URL — `PHI_PROMETHEUS_URL` first, else well-known Services from the
`KubeStore`, cached 30s. PromQL queries live in
[promql.go](../backend/internal/infrastructure/prometheus/promql.go); aggregation
(per-pod → per-resource) in [aggregate.go](../backend/internal/core/metrics/aggregate.go)
and [pods.go](../backend/internal/core/metrics/pods.go). If Prometheus is absent, metrics
features degrade gracefully (a `METRICS_STATUS` message tells the UI).

### 2.7 MCP server (AI agent interface)

[server.go](../backend/internal/api/mcp/server.go) builds an MCP server that wraps the
*same use cases and store* the HTTP layer uses — no parallel logic. Registered tools
([server.go](../backend/internal/api/mcp/server.go)):

| Tool | What it does |
|------|--------------|
| `list_resources` | List resources, filter by namespace/kind/status |
| `get_resource` | Full YAML + conditions + events + metadata for a UID |
| `get_tree` | Build the parent→child dependency tree for a UID |
| `diagnose_resource` | Bundle of failing conditions, error events, parent status — answers "why is X broken?" |
| `get_events` | Recent cluster events |
| `get_resource_metrics` | CPU/mem usage vs requests/limits (needs Prometheus) |
| `get_node_usage` | Per-node usage vs capacity (needs Prometheus) |
| `reconcile_resource` / `suspend_resource` / `resume_resource` | Flux mutations |

Tool implementations are in [tools.go](../backend/internal/api/mcp/tools.go) and
[metricsTools.go](../backend/internal/api/mcp/metricsTools.go). Note `get_tree`
([tools.go](../backend/internal/api/mcp/tools.go)) re-implements tree assembly
backend-side (via `addChildrenToTree` over the flat store) — the one place the backend
builds a tree, because an agent has no MobX store to do it in.

---

## 3. Frontend

### 3.1 Layering & DI

```
ui/views, ui/components   React components (HeroUI + Tailwind)
core/*/usecases           Orchestrate fetching + state mutation
core/*/services           HTTP (fetch), WebSocket, tree assembly
core/*/stores             MobX observable stores (singletons)
```

Dependency injection is **Inversify**, configured in
[inversify.config.ts](../web/src/core/shared/inversify.config.ts). Convention
([](../web/src/core/shared/inversify.config.ts)): concrete classes (stores)
bind to themselves; interfaces (services, infra, notifier) bind under a `TYPES` symbol.
Everything is a singleton.

### 3.2 Bootstrap — `main.tsx`

[main.tsx](../web/src/main.tsx) wires the live data path before React renders:

1. Get the `WebSocketService` singleton and `connect()`
  .
2. Register `HandleWsMessageUseCase` as the WS listener
   — every inbound frame flows through it.
3. Kick off `FetchEventsUseCase`.
4. Render `<Phi />` inside the Inversify `Provider` and `BrowserRouter`.

### 3.3 Inbound message handling

[handleWsMessage.usecase.ts](../web/src/core/realtime/usecases/handleWsMessage.usecase.ts)
is a single `switch` on message type,
routing each kind to a store mutation:

- `RESOURCE_SYNC` → `fluxTreeStore.syncResources(...)` (the full snapshot on connect).
- `RESOURCE_PATCH` → `upsertResource` / `removeResource` (the steady-state stream).
- `LOG` → append to the per-pod log map.
- `EVENT` → `EventsStore`.
- `METRICS_*` → `MetricsStore.apply*`.

### 3.4 The tree pipeline (the signature feature)

This is the frontend's core value-add. Data → tree → layout → graph:

1. **Store ingestion.** [FluxTreeStore](../web/src/core/fluxTree/stores/fluxTree.store.ts)
   holds a flat `Map<uid, KubeResource>`. `syncResources` / `upsertResource` /
   `removeResource` mutate it and convert DTOs via `fromDto`
   ([tree.ts](../web/src/core/fluxTree/models/tree.ts)). It's the most-depended-on
   frontend symbol (36 call sites).
2. **Tree assembly.** [buildTree.ts](../web/src/core/fluxTree/buildTree.ts) is a *pure*
   function: it clears each resource's `children`, groups by `parentIDs[0]`, skips
   self-references/cycles, skips Trivy
   report CRDs (they're a findings overlay, not graph nodes), and roots the tree at the
   `flux-system` Kustomization. The
   store schedules/coalesces rebuilds and exposes `tree` as a MobX `computed`.
3. **Layout.** [LayoutTree.usecase.ts](../web/src/core/fluxTree/usecases/LayoutTree.usecase.ts)
   turns the tree into positioned React Flow nodes/edges.
4. **Render.** [ConnectedGraph.tsx](../web/src/ui/components/connected-graph/ConnectedGraph.tsx)
   and [ResourceTree.tsx](../web/src/ui/components/resource-tree/ResourceTree.tsx) draw it.

Because everything downstream of the store is `computed`/`observer`, a single
`RESOURCE_PATCH` ripples through assembly → re-render automatically. Layout only runs again
when the subtree's shape changes; a status-only patch swaps the data of existing nodes.

### 3.5 Other domains

- **network** — [NetworkTopology.usecase.ts](../web/src/core/network/usecases/NetworkTopology.usecase.ts)
  (58 symbols) reads the same store and builds an ingress→service→pod topology, with a
  pluggable provider model ([traefik.provider.ts](../web/src/core/network/providers/traefik.provider.ts)).
  Rendered by [NetworkGraph.tsx](../web/src/ui/components/network/NetworkGraph.tsx) and its
  synthetic node components (Internet, Entrypoint, MiddlewareWall, …).
- **metrics** — [metrics.store.ts](../web/src/core/metrics/stores/metrics.store.ts) +
  watch use cases; rendered as usage chips and the `MetricsTab`.
- **trivy** — [getTrivyFindings.usecase.ts](../web/src/core/trivy/usecases/getTrivyFindings.usecase.ts)
  → [TrivyFindingsModal.tsx](../web/src/ui/components/widgets/TrivyFindingsModal.tsx).
- **resource actions** — reconcile/suspend/resume/describe/logs use cases call
  [resource.service.impl.ts](../web/src/core/resource/services/impl/resource.service.impl.ts),
  which hits the REST `/api/resource/...` endpoints.

### 3.6 Views & key components

- [Dashboard.view.tsx](../web/src/ui/views/dashboard/Dashboard.view.tsx) — cluster
  overview, widgets, `ClusterInspector`.
- [Resource.view.tsx](../web/src/ui/views/resource/Resource.view.tsx) — the tree/graph +
  [ResourceDetailPanel.tsx](../web/src/ui/components/panel/ResourceDetailPanel.tsx)
  (the tabbed Info/Describe/Logs/Metrics panel, 63 symbols — the richest component).
- [CommandPalette.tsx](../web/src/ui/components/command-palette/CommandPalette.tsx) —
  global fuzzy navigation/actions.

---

## 4. End-to-end: the canonical flow

A HelmRelease starts failing in the cluster. Here's the full path:

1. Kubernetes informer fires `onUpdate` for the HelmRelease →
   [watchResourcesUseCase.go](../backend/internal/core/kubernetes/usecases/watchResourcesUseCase.go).
2. `IsDeepEqual` is false (status changed) → `KubeStore.UpdateResource` →
   `broadcastPatch(PatchOpUpsert, ...)`.
3. `RealtimeService.Broadcast` sends `RESOURCE_PATCH` to every WS client
   ([websocket.go](../backend/internal/infrastructure/websockets/websocket.go)).
4. Browser WS listener → `HandleWsMessageUseCase.execute`
   ([handleWsMessage.usecase.ts](../web/src/core/realtime/usecases/handleWsMessage.usecase.ts))
   → `fluxTreeStore.upsertResource`.
5. MobX invalidates the `tree` computed → `buildTree` re-runs → `ConnectedGraph` swaps
   the resource on the existing node (no new layout) → React Flow re-renders it, now showing a failed condition.
6. The user clicks **Reconcile** → `ReconcileUseCase` → `resource.service` → `PATCH
   /api/resource/{id}/reconcile` → `ReconcileUseCase` (backend) → `FluxService`
   annotates the object → the resulting cluster change flows back through steps 1–5.

The same failing HelmRelease is equally visible to an AI agent via the MCP
`diagnose_resource` tool, which reads the identical `KubeStore`.

---

## 5. Working in this codebase

### Build & run

```bash
make build            # backend + frontend
make run-be           # backend with -tags localdev (no embedded frontend needed)
cd web && yarn dev    # frontend dev server (Vite, :5173)
make test             # all tests
make backend-mocks    # regenerate mockery mocks (run inside `nix develop`)
make swagger          # regenerate OpenAPI docs
```

Config: backend via flags/env (`-port`, `PHI_DEV`, `PHI_KUBE_CONFIG_PATH`,
`PHI_ALLOWED_ORIGIN`, `PHI_LOG_LEVEL`, `PHI_KUBE_QPS/BURST`, `PHI_PROMETHEUS_URL/ENABLED`),
read and validated once in [config.go](../backend/internal/config/config.go); frontend via optional
`web/.env` (`VITE_URL`, `VITE_WS`, `VITE_VERSION`) falling back to the serving origin.

### Where to make a change

| You want to… | Start here |
|--------------|-----------|
| Support a new resource kind's fields | [mapper.go](../backend/internal/infrastructure/kubernetes/mapper.go) + [registry.go](../backend/internal/infrastructure/kubernetes/registry.go); frontend [resources.const.ts](../web/src/core/fluxTree/constants/resources.const.ts) + an icon in [iconRegistry.tsx](../web/src/ui/components/resource-icon/iconRegistry.tsx) |
| Add a real-time message type | [realtime/const.go](../backend/internal/core/realtime/const.go) → a Broadcast producer → frontend [realtime.const.ts](../web/src/core/realtime/constants/realtime.const.ts) + a case in [handleWsMessage.usecase.ts](../web/src/core/realtime/usecases/handleWsMessage.usecase.ts) |
| Add a REST endpoint | a use case in [core/kubernetes/usecases](../backend/internal/core/kubernetes/usecases) → method on [resourceController.go](../backend/internal/api/http/resourceController.go) → register in `RegisterRoutes` → provide in [main.go](../backend/cmd/phi/main.go) |
| Add an MCP tool | implement in [tools.go](../backend/internal/api/mcp/tools.go) → register in [server.go](../backend/internal/api/mcp/server.go) |
| Change how the tree is shaped | [buildTree.ts](../web/src/core/fluxTree/buildTree.ts) (assembly) / [LayoutTree.usecase.ts](../web/src/core/fluxTree/usecases/LayoutTree.usecase.ts) (layout) |
| Add a frontend use case/service | implement → bind in [inversify.config.ts](../web/src/core/shared/inversify.config.ts) + add a `TYPES` symbol |

### Conventions to respect

- **Comments are minimal by design** (see [CLAUDE.md](../CLAUDE.md)): explain *why*,
  never narrate *what*. Hard cap 1.2 comment-lines per statement; most code has none.
- **`Resource` uses explicit per-kind typed fields** — don't refactor it into a
  generic metadata bag.
- **Use cases are one-action structs** on both sides (`Execute`/`execute`). Keep that
  shape even for trivial single-call actions.
- **The backend stays tree-agnostic** — keep ownership assembly on the consumer side
  (frontend store / MCP tool), not in a backend service.

### Testing

Go uses **testify** + **mockery v3** mocks checked into
[backend/internal/testing/testdata](../backend/internal/testing/testdata) (imported as
`github.com/timp4w/phi/internal/testing/testdata`). Regenerate only via
`make backend-mocks` from inside `nix develop`. Frontend uses **vitest** + Testing Library; shared fixtures
in [web/src/test](../web/src/test). Most modules have a colocated `*_test.go` / `*.test.ts`.

> Known gotcha: `go test ./internal/...` fails on `staticController_prod.go`'s
> `//go:embed` unless the frontend was built first. Use the localdev tag or build the
> frontend; this is pre-existing.
