# Pipeline dataset — build pur-Go, image distroless nonroot. Le LWIN (.xlsx, CC BY)
# est embarqué pour rejouer la donnée n'importe où (CI). Le contrat proto/gen vient
# du module app (source de vérité) : en monorepo le contexte de build est la RACINE
# (cf. Taskfile docker) et le workspace résout app. À la séparation en repos, retirer
# go.work/replace et utiliser un require versionné de github.com/floc/floc.
FROM golang:1.26-bookworm AS builder
WORKDIR /src
COPY go.work go.work.sum* ./
COPY app ./app
COPY dataset ./dataset
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build,rw \
    cd dataset && CGO_ENABLED=0 GOARCH=${TARGETARCH:-amd64} go build -o /out/dataset .

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION="unknown"
ENV VERSION=${VERSION}
COPY --from=builder /out/dataset /dataset
COPY --from=builder /src/dataset/data /data
WORKDIR /
ENTRYPOINT ["/dataset"]
CMD ["build"]
