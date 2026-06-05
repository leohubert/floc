# Backend Floc — image distroless nonroot, un seul artefact (SPA embarquée).
# 1) build du front (Vite → internal/webui/dist) ; 2) build Go pur (CGO off :
# modernc.org/sqlite est pur Go) embarquant la SPA. Multi-arch via TARGETARCH.

FROM node:22-bookworm AS web
WORKDIR /app
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./web/
RUN cd web && pnpm install --frozen-lockfile
COPY web ./web
RUN cd web && pnpm build   # → /app/internal/webui/dist

FROM golang:1.26-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY cmd ./cmd
COPY internal ./internal
COPY gen ./gen
COPY --from=web /app/internal/webui/dist ./internal/webui/dist
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build,rw \
    CGO_ENABLED=0 GOARCH=${TARGETARCH:-amd64} go build -o /out/floc .

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION="unknown"
ENV VERSION=${VERSION}
COPY --from=builder /out/floc /floc
ENTRYPOINT ["/floc"]
CMD ["api"]
