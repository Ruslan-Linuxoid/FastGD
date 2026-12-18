package upload

import (
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const longestWait = time.Hour

const clockSlack = time.Minute

type queue struct {
	store Rows
	log   *slog.Logger

	picking sync.Mutex

	sending map[stored.Ino]bool
}

func (q *queue) due(now time.Time, busy []stored.Ino) []Op {
	q.picking.Lock()
	defer q.picking.Unlock()
	skip := slices.Clone(busy)
	for ino := range q.sending {
		skip = append(skip, ino)
	}

	if err := q.store.forgetFutureWaits(now, longestWait+clockSlack); err != nil {
		q.log.Error("forget the waits a clock that went back left", "err", err)
	}

	if err := q.store.RequeueSending(skip...); err != nil {
		q.log.Error("requeue the operations left being sent", "err", err)
	}
	ops, err := q.store.readyOps(now, readyBatch, skip)
	if err != nil {
		q.log.Error("list the operations due", "err", err)
		return nil
	}
	var out []Op
	for _, op := range ops {
		if !q.sending[op.Ino] {
			q.sending[op.Ino] = true
			out = append(out, op)
		}
	}
	for _, op := range out {
		if err := q.store.startOp(op.ID); err != nil {
			q.log.Error("start an operation", "id", op.ID, "err", err)
		}
	}
	return out
}

func (q *queue) sent(ino stored.Ino) {
	q.picking.Lock()
	defer q.picking.Unlock()
	delete(q.sending, ino)
}

func (q *queue) idle() bool {
	q.picking.Lock()
	defer q.picking.Unlock()
	return len(q.sending) == 0
}

func (q *queue) requeue(op Op) {
	if err := q.store.requeueOp(op); err != nil {
		q.log.Error("requeue an operation", "id", op.ID, "err", err)
	}
}
