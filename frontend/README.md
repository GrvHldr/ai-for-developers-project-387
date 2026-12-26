# Frontend

Web client for the Call Booking Calendar service: React + Vite + TypeScript with shadcn/ui components.

Run from the repository root:

```bash
make dev-frontend
```

The typed API client lives in `src/api/gen` and is generated from the OpenAPI specification produced by the TypeSpec contract (`api/openapi.yaml`). Regenerate it with:

```bash
make generate-frontend
```

## E2E tests

Browser tests live in `e2e/` and run against real servers: Playwright boots the
Go backend on `:8081` and the Vite dev server on `:5174` (proxied to that
backend) and drives Chromium through the booking flow.

```bash
# once: download the Chromium build
cd frontend && npx playwright install chromium
# from the repository root
make test-e2e
```

Project-wide documentation: see the [root README](../README.md).
