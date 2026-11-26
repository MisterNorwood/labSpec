package logring

import (
	"log/slog"
	"testing"
)

func TestRing(t *testing.T) {
	r := New(2)
	log := slog.New(r.Handler(slog.DiscardHandler)).With("watch", "w")
	log.Info("a", "n", 1)
	log.Warn("b")
	log.Error("c", "err", "boom")
	es := r.Entries()
	if len(es) != 2 || es[0].Msg != "c" || es[0].Attrs != "watch=w err=boom" || es[1].Msg != "b" || es[0].Level != slog.LevelError {
		t.Fatalf("%+v", es)
	}
}
