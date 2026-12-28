# --- ЭТАП 1: СБОРКА ---
FROM golang:1.27-alpine AS builder

# gcc/musl-dev/make не нужны: сборка с CGO_ENABLED=0, cgo-зависимостей нет.
RUN apk add --no-cache git
WORKDIR /app
COPY . .
ARG SERVICE_NAME
# Кеш модулей и артефактов компиляции переживает пересборки (BuildKit cache mounts),
# иначе каждый билд заново качает все зависимости.
RUN --mount=type=cache,target=/go/pkg/mod go work sync
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/bin/service ./services/${SERVICE_NAME}/cmd/app/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
RUN addgroup -S appgroup && adduser -S appuser -G appgroup
WORKDIR /app
COPY --from=builder /app/bin/service /app/service
RUN chown -R appuser:appgroup /app
USER appuser
CMD ["/app/service"]