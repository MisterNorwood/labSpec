// Package logring keeps the latest log records in memory for the status page.
package logring

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	Time  time.Time
	Level slog.Level
	Msg   string
	Attrs string
}

type Ring struct {
	mu   sync.Mutex
	buf  []Entry
	next int
	full bool
}

func New(n int) *Ring { return &Ring{buf: make([]Entry, n)} }

// Entries: newest first.
func (r *Ring) Entries() []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.next
	if r.full {
		n = len(r.buf)
	}
	out := make([]Entry, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, r.buf[(r.next-i+len(r.buf))%len(r.buf)])
	}
	return out
}

func (r *Ring) add(e Entry) {
	r.mu.Lock()
	r.buf[r.next] = e
	r.next = (r.next + 1) % len(r.buf)
	r.full = r.full || r.next == 0
	r.mu.Unlock()
}

// Handler tees records into r, then passes them to next.
func (r *Ring) Handler(next slog.Handler) slog.Handler { return &handler{r: r, next: next} }

type handler struct {
	r      *Ring
	next   slog.Handler
	prefix string // WithAttrs/WithGroup, preformatted
	group  string
}

// Ring keeps Info+ whatever next accepts.
func (h *handler) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= slog.LevelInfo || h.next.Enabled(ctx, l)
}

func (h *handler) Handle(ctx context.Context, rec slog.Record) error {
	var b strings.Builder
	b.WriteString(h.prefix)
	rec.Attrs(func(a slog.Attr) bool {
		writeAttr(&b, h.group, a)
		return true
	})
	if rec.Level >= slog.LevelInfo {
		h.r.add(Entry{rec.Time, rec.Level, rec.Message, strings.TrimSpace(b.String())})
	}
	if !h.next.Enabled(ctx, rec.Level) {
		return nil
	}
	return h.next.Handle(ctx, rec)
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	var b strings.Builder
	b.WriteString(h.prefix)
	for _, a := range as {
		writeAttr(&b, h.group, a)
	}
	return &handler{h.r, h.next.WithAttrs(as), b.String(), h.group}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{h.r, h.next.WithGroup(name), h.prefix, h.group + name + "."}
}

func writeAttr(b *strings.Builder, group string, a slog.Attr) {
	fmt.Fprintf(b, " %s%s=%v", group, a.Key, a.Value.Resolve())
}
