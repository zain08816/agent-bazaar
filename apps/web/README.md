# Agent Bazaar web app

The web app is built with React, TypeScript, Vite, and Tailwind CSS. It contains the project overview, an interactive negotiation demo, documentation, and an API reference.

Start the Go server from the repository root:

```bash
go run ./cmd/agent-bazaar serve
```

In another terminal, with Node.js 22.12 or later:

```bash
cd apps/web
npm ci
npm run dev
```

Open http://localhost:5173. The development server proxies `/v1` requests to `http://127.0.0.1:8080`.

| Route | Page |
| --- | --- |
| `/` | Overview |
| `/demo` | Interactive negotiation demo |
| `/docs` | Documentation |
| `/api` | API reference |

## Checks and production build

From `apps/web`:

```bash
npm run lint
npm run build
```

The build is written to `apps/web/dist`. To serve it with the Go server, run from the repository root:

```bash
go run ./cmd/agent-bazaar serve --static apps/web/dist
```
