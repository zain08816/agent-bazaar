FROM node:22-alpine AS web
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci
COPY apps/web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
COPY schemas ./schemas
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/agent-bazaar ./cmd/agent-bazaar

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 agentbazaar \
    && adduser -S -D -H -u 10001 -G agentbazaar agentbazaar \
    && mkdir -p /data /run/agent-bazaar \
    && for service in buyer directory merchant-premium merchant-budget merchant-warranty; do \
         mkdir -p /init/$service; \
       done \
    && chown -R 10001:10001 /data /run/agent-bazaar /init
WORKDIR /app
COPY --from=build /out/agent-bazaar /usr/local/bin/agent-bazaar
COPY --from=web /src/apps/web/dist /app/web
COPY examples /app/examples
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/agent-bazaar"]
CMD ["serve", "--addr", "0.0.0.0:8080", "--db", "/data/agent-bazaar.db", "--static", "/app/web"]
