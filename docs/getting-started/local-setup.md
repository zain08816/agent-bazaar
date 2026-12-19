# Local Setup

## Requirements

- Go 1.22+
- Node 20+ (web app)

## Backend

```bash
go test ./...
go vet ./...
go build -o agentpay ./cmd/agentpay
./agentpay serve --addr :8080
# optional SPA:
./agentpay serve --static apps/web/dist
```

## Web

```bash
cd apps/web
npm install
npm run dev      # proxies /v1 → :8080
npm run build
npx tsc --noEmit
```

## Python prototype (archived)

`packages/` and `apps/demo/` are the earlier Python v1 prototype. Prefer `cmd/agentpay` for all new work so the demo and API share one engine.
