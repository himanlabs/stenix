#!/usr/bin/env bash
set -euo pipefail

LLAMA_PID=""
STENIX_PID=""

cleanup() {
  echo "[entrypoint] Shutting down Stenix stack..."
  [ -n "$STENIX_PID" ] && kill -TERM "$STENIX_PID" 2>/dev/null || true
  [ -n "$LLAMA_PID" ] && kill -TERM "$LLAMA_PID" 2>/dev/null || true
  wait
}
trap cleanup SIGTERM SIGINT

if [ "${STENIX_FOLD:-${STENO_FOLD:-${SLIVER_FOLD:-false}}}" = "true" ]; then
  if [ -f "${MODEL_PATH:-}" ]; then
    LLAMA_BIN="$(command -v llama-server || echo /app/llama-server)"
    echo "[entrypoint] Starting stenix-fold sidecar ($LLAMA_BIN) on 127.0.0.1:9931..."
    "$LLAMA_BIN" \
      -m "$MODEL_PATH" \
      --host 127.0.0.1 \
      --port 9931 \
      -c "${LLAMA_CTX_SIZE:-8192}" \
      -t "${LLAMA_THREADS:-4}" \
      --log-disable &
    LLAMA_PID=$!

    for _ in $(seq 1 30); do
      if curl -fsS http://127.0.0.1:9931/health >/dev/null 2>&1; then
        echo "[entrypoint] stenix-fold sidecar ready."
        break
      fi
      sleep 0.5
    done
  else
    echo "[entrypoint] WARNING: STENIX_FOLD=true but MODEL_PATH ($MODEL_PATH) not found; running deterministic pruning only."
  fi
fi

/usr/local/bin/stenix &
STENIX_PID=$!
wait "$STENIX_PID"
