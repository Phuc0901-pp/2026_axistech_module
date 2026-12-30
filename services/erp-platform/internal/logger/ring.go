package logger

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// LogEntry represents one redacted structured log line captured in memory.
type LogEntry struct {
	TimestampUTC  string         `json:"timestamp_utc"`
	Service       string         `json:"service"`
	Level         string         `json:"level"`
	Message       string         `json:"message"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	Fields        map[string]any `json:"fields,omitempty"`
}

// LogRingBuffer is a thread-safe bounded io.Writer that stores recent redacted JSON logs.
type LogRingBuffer struct {
	mu       sync.RWMutex
	cap      int
	items    []LogEntry
	partial  bytes.Buffer
	service  string
}

// NewLogRingBuffer creates a bounded ring buffer for structured slog JSON output.
func NewLogRingBuffer(capacity int) *LogRingBuffer {
	if capacity <= 0 {
		capacity = 500
	}
	return &LogRingBuffer{
		cap:     capacity,
		items:   make([]LogEntry, 0, minInt(capacity, 64)),
		service: "go-erp",
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func redactNested(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			if isSensitiveKey(k) {
				out[k] = RedactedValue
			} else {
				out[k] = redactNested(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, val := range tv {
			out[i] = redactNested(val)
		}
		return out
	default:
		return v
	}
}

func (b *LogRingBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.partial.Write(p)
	for {
		raw := b.partial.Bytes()
		idx := bytes.IndexByte(raw, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSpace(string(raw[:idx]))
		b.partial.Next(idx + 1)
		if line == "" {
			continue
		}
		b.appendLineLocked(line)
	}
	if b.partial.Len() > 1<<16 {
		b.partial.Reset()
	}
	return len(p), nil
}

func (b *LogRingBuffer) appendLineLocked(line string) {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		b.pushEntryLocked(LogEntry{
			TimestampUTC: time.Now().UTC().Format(time.RFC3339Nano),
			Service:      b.service,
			Level:        "INFO",
			Message:      line,
		})
		return
	}
	entry := LogEntry{
		Service: b.service,
		Level:   "INFO",
	}
	fields := make(map[string]any)
	for k, v := range parsed {
		switch k {
		case "time":
			if s, ok := v.(string); ok {
				entry.TimestampUTC = s
			}
		case "level":
			if s, ok := v.(string); ok {
				entry.Level = strings.ToUpper(s)
			}
		case "msg":
			if s, ok := v.(string); ok {
				entry.Message = s
			}
		case "correlation_id":
			if s, ok := v.(string); ok {
				entry.CorrelationID = s
			}
		default:
			if isSensitiveKey(k) {
				fields[k] = RedactedValue
			} else {
				fields[k] = redactNested(v)
			}
		}
	}
	if entry.TimestampUTC == "" {
		entry.TimestampUTC = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if len(fields) > 0 {
		entry.Fields = fields
	}
	b.pushEntryLocked(entry)
}

func (b *LogRingBuffer) pushEntryLocked(e LogEntry) {
	if len(b.items) >= b.cap {
		copy(b.items, b.items[1:])
		b.items[len(b.items)-1] = e
		return
	}
	b.items = append(b.items, e)
}

// Entries returns up to `limit` most recent log entries ordered oldest-to-newest.
func (b *LogRingBuffer) Entries(limit int) []LogEntry {
	if b == nil {
		return []LogEntry{}
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	total := len(b.items)
	if limit <= 0 || limit > total {
		limit = total
	}
	out := make([]LogEntry, limit)
	copy(out, b.items[total-limit:])
	return out
}
