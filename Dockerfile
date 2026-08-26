# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/analizator ./cmd/analizator

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata curl
WORKDIR /app
COPY --from=build /out/analizator /app/analizator
COPY configs /app/configs
ENV HTTP_ADDR=:8088 \
    TENDERS_ROOT=/data/tenders \
    CHECKLISTS_DIR=/app/configs/checklists \
    PROMPTS_DIR=/app/configs/prompts \
    LM_STUDIO_ENDPOINTS_FILE=/app/configs/lm_studio.yaml \
    BOOT_LOG_DIR=/app/logs
EXPOSE 8088
VOLUME ["/data/tenders"]
HEALTHCHECK --interval=10s --timeout=5s --start-period=5s --retries=10 \
  CMD curl -fsS http://127.0.0.1:8088/health || exit 1
ENTRYPOINT ["/app/analizator"]
