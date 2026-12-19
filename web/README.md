# Phi Web Frontend

## Requirements

- Node.js (22.13+)
- Yarn

## Getting Started

### 1. Clone the repository

```sh
git clone https://github.com/timp4w/phi.git
cd phi/web
```

### 2. Development Environment (Recommended)

If you use [Nix flakes](https://nixos.wiki/wiki/Flakes):

```sh
nix develop
```

This provides Node.js, Yarn, and other dependencies.

### 3. Install dependencies

```sh
yarn install
```

### 4. Set the `./web/.env` file values

```sh
VITE_VERSION=local
VITE_URL=http://localhost:8080
VITE_WS=ws://localhost:8080/ws
```

The backend must allow this origin; see [Run locally](../backend/README.md#4-run-locally).

### 5. Run the development server

```sh
yarn dev
```

The app will be available at [http://localhost:5173](http://localhost:5173) by default.

### 6. Build for production

```sh
yarn build
```

### 7. Lint and format

```sh
yarn lint
```

## Project Structure

- `src/` — Main source code for the frontend
  - `core/` — Core application logic, organized by domain:
    - `fluxTree/` — Flux tree models, services, and use cases
    - `http/` — HTTP services
    - `metrics/` — Prometheus usage data
    - `network/` — Network topology graph
    - `realtime/` — Real-time models and services
    - `resource/` — Resource-related logic
    - `shared/` — Shared utilities and types
    - `trivy/` — Trivy security findings
    - `utils/` — General-purpose utility functions
  - `infrastructure/` — Backend integration utilities
  - `ui/` — UI components and views
    - `assets/` — Static assets (images, icons, etc.)
    - `components/` — Reusable React components
    - `routes/` — Application routes
    - `shared/` — Shared UI components
    - `views/` — Page-level views
  - `index.scss` — Global styles
  - `main.tsx` — Application entrypoint
- `public/` — Static files served at the root
- `vite.config.ts` — Vite configuration
- `tsconfig*.json` — TypeScript configuration
- `eslint.config.js` — ESLint configuration
