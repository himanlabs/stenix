#!/usr/bin/env bash
set -euo pipefail

LLAMA_PID=""
STENO_PID=""

cleanup() {
  echo "[entrypoint] Shutting down Steno stack..."
  [ -n "$STENO_PID" ] && kill -TERM "$STENO_PID" 2>/dev/null || true
  [ -n "$LLAMA_PID" ] && kill -TERM "$LLAMA_PID" 2>/dev/null || true
  wait
}
trap cleanup SIGTERM SIGINT

if [ "${STENO_FOLD:-${SLIVER_FOLD:-false}}" = "true" ]; then
  if [ -f "${MODEL_PATH:-}" ]; then
    LLAMA_BIN="$(command -v llama-server || echo /app/llama-server)"
    echo "[entrypoint] Starting steno-fold sidecar ($LLAMA_BIN) on 127.0.0.1:9931..."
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
        echo "[entrypoint] steno-fold sidecar ready."
        break
      fi
      sleep 0.5
    done
  else
    echo "[entrypoint] WARNING: STENO_FOLD=true but MODEL_PATH ($MODEL_PATH) not found; running deterministic pruning only."
  fi
fi

/usr/local/bin/steno &
STENO_PID=$!
wait "$STENO_PID"
