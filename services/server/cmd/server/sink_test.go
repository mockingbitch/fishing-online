package main

import (
	"testing"

	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// orderLog records the calls of the sink and the invalidator in order.
type orderLog struct {
	calls  []string
	refuse bool
}

func (o *orderLog) Submit(store.CatchRecord) bool {
	o.calls = append(o.calls, "submit")
	return !o.refuse
}

func (o *orderLog) Invalidate(uuid.UUID) { o.calls = append(o.calls, "invalidate") }

// TestInvalidatingSinkQueuesBeforeInvalidating: the record must be pending
// before the cached journal is dropped, or a read started in between could
// be cached without the fish.
func TestInvalidatingSinkQueuesBeforeInvalidating(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		log := &orderLog{refuse: refuse}
		s := invalidatingSink{sink: log, journal: log}
		if ok := s.Submit(store.CatchRecord{UserID: uuid.UUID{1}}); ok == refuse {
			t.Errorf("refuse=%v: Submit returned %v; it must pass the sink's answer through", refuse, ok)
		}
		if len(log.calls) != 2 || log.calls[0] != "submit" || log.calls[1] != "invalidate" {
			t.Errorf("refuse=%v: calls %v, want submit then invalidate", refuse, log.calls)
		}
	}
}
