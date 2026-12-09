# syntax=docker/dockerfile:1

# Build stage: keep the Go version in sync with go.mod.
FROM golang:1.27.4-alpine AS build
WORKDIR /src

# Download modules in their own layer so code changes reuse it.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
# CGO off gives a static binary that runs on the distroless base below.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/platewatch ./cmd/platewatch

# Runtime stage: no shell or package manager, only the binary and CA certificates.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/platewatch /platewatch
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/platewatch"]
