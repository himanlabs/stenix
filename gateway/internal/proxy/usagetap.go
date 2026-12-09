package proxy

import (
	"bytes"
	"io"
	"net/http"
	"sync"

	"stenix/internal/model"
	"stenix/internal/pricing"
	"stenix/internal/store"
)

const (
	maxUsageJSONTap = 512 * 1024
	maxUsageSSELine = 256 * 1024
)

type sseFlusherWriter struct {
	http.ResponseWriter
}

func (w *sseFlusherWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type usageTapReadCloser struct {
	inner     io.ReadCloser
	reqID     string
	store     *store.SQLiteStore
	isSSE     bool
	jsonBuf   bytes.Buffer
	lineBuf   []byte
	usage     model.ProviderUsage
	closeOnce sync.Once
}

func (u *usageTapReadCloser) Read(p []byte) (int, error) {
	n, err := u.inner.Read(p)
	if n > 0 {
		chunk := p[:n]
		if u.isSSE {
			u.consumeSSEChunk(chunk)
		} else if u.jsonBuf.Len() < maxUsageJSONTap {
			remain := maxUsageJSONTap - u.jsonBuf.Len()
			if len(chunk) > remain {
				u.jsonBuf.Write(chunk[:remain])
			} else {
				u.jsonBuf.Write(chunk)
			}
		}
	}
	return n, err
}

func (u *usageTapReadCloser) consumeSSEChunk(chunk []byte) {
	if len(u.lineBuf)+len(chunk) > maxUsageSSELine {
		u.lineBuf = u.lineBuf[:0]
		return
	}
	u.lineBuf = append(u.lineBuf, chunk...)
	for {
		idx := bytes.IndexByte(u.lineBuf, '\n')
		if idx < 0 {
			break
		}
		line := bytes.TrimSpace(u.lineBuf[:idx])
		u.lineBuf = u.lineBuf[idx+1:]
		u.processSSELine(line)
	}
}

func (u *usageTapReadCloser) processSSELine(line []byte) {
	if !bytes.HasPrefix(line, []byte("data:")) {
		return
	}
	payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
	if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) || !bytes.Contains(payload, []byte("usage")) {
		return
	}
	if parsed, ok := pricing.ParseUsageJSON(payload); ok || parsed.Model != "" {
		u.usage.Merge(parsed)
	}
}

func (u *usageTapReadCloser) Close() error {
	err := u.inner.Close()
	u.closeOnce.Do(func() {
		if u.isSSE {
			if len(u.lineBuf) > 0 {
				u.processSSELine(bytes.TrimSpace(u.lineBuf))
				u.lineBuf = nil
			}
		} else if u.jsonBuf.Len() > 0 {
			if parsed, ok := pricing.ParseUsageJSON(u.jsonBuf.Bytes()); ok || parsed.Model != "" {
				u.usage.Merge(parsed)
			}
		}

		if u.usage.PromptTokens > 0 || u.usage.CachedTokens > 0 || u.usage.CacheCreationTokens > 0 || u.usage.CompletionTokens > 0 || u.usage.Model != "" {
			u.store.RecordUsage(model.UsageUpdate{
				RequestID:           u.reqID,
				Model:               u.usage.Model,
				PromptTokens:        u.usage.PromptTokens,
				CachedTokens:        u.usage.CachedTokens,
				CacheCreationTokens: u.usage.CacheCreationTokens,
				CompletionTokens:    u.usage.CompletionTokens,
				ReportedCostUSD:     u.usage.ReportedCostUSD,
			})
		}
	})
	return err
}
