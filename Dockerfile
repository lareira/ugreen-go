# Build stage: compile the static binary.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ugreen-mcp ./cmd/ugreen-mcp

# Runtime stage: minimal image with CA certificates (needed when
# UGREEN_INSECURE is false and the NAS presents a CA-signed cert).
FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /out/ugreen-mcp /usr/local/bin/ugreen-mcp
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/ugreen-mcp"]