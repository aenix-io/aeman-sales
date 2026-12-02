# syntax=docker/dockerfile:1

# 1. Build the UI into web/dist (arch-independent; built on the host arch).
FROM --platform=$BUILDPLATFORM node:20-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. Build the static Go binary (embeds web/dist), cross-compiled from the
#    host arch to the target arch without emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG VERSION=docker
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /aeman-sales ./cmd/aeman-sales
# A nonroot-owned /data, so the clone's volume mounted here is writable.
RUN mkdir -p /data && chown 65532:65532 /data

# 3. Runtime: distroless static (CA certificates and time zones included),
#    as the nonroot user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /aeman-sales /aeman-sales
COPY --from=build --chown=65532:65532 /data /data
USER 65532:65532
ENV AEMAN_SALES_LISTEN=0.0.0.0:8080 AEMAN_SALES_DATA=/data
EXPOSE 8080
ENTRYPOINT ["/aeman-sales"]
CMD ["serve"]
