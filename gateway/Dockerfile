# Stage 1: Compile static Steno Go binary
FROM golang:1.27-bookworm AS go-builder

WORKDIR /src
COPY go.mod go.sum* ./
COPY *.go ./
RUN go mod tidy && go mod download && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/steno .

# Stage 2: Package Steno + llama-server in one runtime image
FROM ghcr.io/ggml-org/llama.cpp:server AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

COPY --from=go-builder /out/steno /usr/local/bin/steno
COPY entrypoint.sh /usr/local/bin/entrypoint.sh

RUN chmod +x /usr/local/bin/steno /usr/local/bin/entrypoint.sh \
    && mkdir -p /data /models

ENV PORT=8080 \
    CONTROL_PORT=9090 \
    UPSTREAM_URL=https://openrouter.ai/api \
    STENO_MODE=active \
    STENO_CACHE_MODE=prefix_lock \
    STENO_KEEP_RECENT=3 \
    STENO_FOLD=true \
    STENO_SAFE=flag \
    STENO_UNTRUSTED_LABEL=false \
    STENO_STEP_CACHE=true \
    FOLD_MIN_BYTES=3000 \
    FOLD_CHUNK_SIZE=6 \
    FOLD_TIMEOUT_MS=1500 \
    FOLD_ENDPOINT=http://127.0.0.1:9931/v1/chat/completions \
    STENO_DB=/data/steno.db \
    MODEL_PATH=/models/qwen2.5-1.5b-instruct-q5_k_m.gguf \
    LLAMA_THREADS=4 \
    LLAMA_CTX_SIZE=8192

EXPOSE 8080 9090

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:${CONTROL_PORT}/api/stats >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
