# Stage 1: Compile static Stenix Go binary
FROM golang:1.27-bookworm AS go-builder

WORKDIR /src
COPY go.mod go.sum* ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod download && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/stenix ./cmd/stenix

# Stage 2: Package Stenix + llama-server in one runtime image
FROM ghcr.io/ggml-org/llama.cpp:server AS runtime

RUN if ! command -v curl >/dev/null 2>&1 || [ ! -d /etc/ssl/certs ]; then \
        rm -rf /var/lib/apt/lists/* && \
        apt-get update -o Acquire::Retries=5 && \
        apt-get install -y --no-install-recommends ca-certificates curl && \
        rm -rf /var/lib/apt/lists/*; \
    fi

COPY --from=go-builder /out/stenix /usr/local/bin/stenix
COPY entrypoint.sh /usr/local/bin/entrypoint.sh

RUN sed -i 's/\r$//' /usr/local/bin/entrypoint.sh && \
    chmod +x /usr/local/bin/stenix /usr/local/bin/entrypoint.sh && \
    mkdir -p /data /models

ENV PORT=8080 \
    CONTROL_PORT=9090 \
    UPSTREAM_URL=https://openrouter.ai/api \
    STENIX_MODE=shadow \
    STENIX_CACHE_MODE=prefix_lock \
    STENIX_KEEP_RECENT=3 \
    STENIX_FOLD=false \
    STENIX_SAFE=flag \
    STENIX_UNTRUSTED_LABEL=false \
    STENIX_DROP_ARIA_HIDDEN=false \
    STENIX_STEP_CACHE=true \
    STENIX_CANARY_PCT=0 \
    STENIX_UI_ORIGIN=http://localhost:3000 \
    FOLD_MIN_BYTES=3000 \
    FOLD_CHUNK_SIZE=6 \
    FOLD_TIMEOUT_MS=1500 \
    FOLD_ENDPOINT=http://127.0.0.1:9931/v1/chat/completions \
    STENIX_DB=/data/stenix.db \
    MODEL_PATH=/models/qwen2.5-1.5b-instruct-q5_k_m.gguf \
    LLAMA_THREADS=4 \
    LLAMA_CTX_SIZE=8192

EXPOSE 8080 9090

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:${CONTROL_PORT}/api/stats >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
