FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/server ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates wget && \
    adduser -D -g '' appuser

COPY --from=builder /bin/server /bin/server
COPY web /web

USER appuser

EXPOSE 8080

ENTRYPOINT ["/bin/server"]
