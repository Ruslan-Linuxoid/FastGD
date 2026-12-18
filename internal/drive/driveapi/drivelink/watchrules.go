package drivelink

import (
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func (r *watch) due() time.Time {
	if !r.background {
		return r.dueOfAProgram()
	}
	switch r.phase {
	case connecting:
		return r.start.Add(connectTimeout)
	case sending, receiving:
		return r.last.Add(stallTimeout)
	case waiting, answered:
	}
	next := r.last.Add(offlineCheck)
	for !next.After(r.w.pace.clock.Now()) {
		next = next.Add(offlineCheck)
	}
	if silent := r.last.Add(answerSilence); silent.Before(next) {
		return silent
	}
	return next
}

func (r *watch) dueOfAProgram() time.Time {
	switch r.phase {
	case connecting, waiting:
		if r.wired {
			return r.last.Add(stepTimeout)
		}
	case answered, receiving:
		return r.last.Add(r.w.idle)
	case sending:
	}
	return time.Time{}
}

func (r *watch) overdue() error {
	if !r.background {
		return r.overdueOfAProgram()
	}
	still := r.w.pace.clock.Since(r.last)
	switch r.phase {
	case connecting:
		if r.w.pace.clock.Since(r.start) >= connectTimeout {
			return fmt.Errorf("%w: no connection to Drive in %v", driveerrors.ErrStalled, connectTimeout)
		}
	case sending, receiving:
		if still >= stallTimeout {
			return fmt.Errorf("%w: the transfer stopped for %v", driveerrors.ErrStalled, stallTimeout)
		}
	case waiting, answered:
		if still >= answerSilence {
			return fmt.Errorf("%w: Drive kept silent for %v", driveerrors.ErrStalled, answerSilence)
		}
		if still >= offlineCheck && r.w.pace.isOffline() {
			return fmt.Errorf("%w: nothing moved for %v and the network is down", driveerrors.ErrStalled,
				still.Truncate(time.Second))
		}
	}
	return nil
}

func (r *watch) overdueOfAProgram() error {
	if at := r.dueOfAProgram(); at.IsZero() || r.w.pace.clock.Now().Before(at) {
		return nil
	}
	switch r.phase {
	case connecting:
		return fmt.Errorf("%w: no connection to Drive in %v", driveerrors.ErrStalled, stepTimeout)
	case waiting:
		return fmt.Errorf("%w: Drive did not answer in %v", driveerrors.ErrStalled, stepTimeout)
	case sending, answered, receiving:
	}
	return fmt.Errorf("%w: the body of the answer went silent", driveerrors.ErrStalled)
}
