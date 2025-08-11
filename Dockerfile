# --- Build stage ---
FROM golang:1.23-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git

# Cache deps
COPY go.mod go.sum ./
RUN go mod download

# Copy source & tidy
COPY . .
RUN go mod tidy

# Build
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /dm ./cmd/api

# --- Run stage ---
FROM gcr.io/distroless/base-debian12
WORKDIR /
COPY --from=builder /dm /dm
COPY wordlists /wordlists
ENV GIN_MODE=release
EXPOSE 8080
ENTRYPOINT ["/dm"]
