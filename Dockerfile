FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -o /out/worker ./cmd/worker && \
    CGO_ENABLED=0 go build -trimpath -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-feed ./cmd/import-feed && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-usda-rentals ./cmd/import-usda-rentals && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-boston-apartments ./cmd/import-boston-apartments && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-metrolist ./cmd/import-metrolist && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-nyrentals ./cmd/import-nyrentals && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-nyc-owners ./cmd/import-nyc-owners && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-property-photos ./cmd/import-property-photos && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-property-amenities ./cmd/import-property-amenities && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-partner-listings ./cmd/import-partner-listings && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-buildium ./cmd/import-buildium && \
    CGO_ENABLED=0 go build -trimpath -o /out/import-minneapolis-violations ./cmd/import-minneapolis-violations
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ /usr/local/bin/
USER 65532:65532
CMD ["api"]
