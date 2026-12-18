package refusals

import (
	"net/http"
	"sync"
	"time"
)

type Limits struct {
	mu sync.Mutex

	maxChildren, maxDepth int

	signInRefused bool

	quota  int
	window time.Duration
	spent  []spent

	refused int

	reads, writes perSecond

	uploadLimit bool
	storageFull bool

	onChunks bool

	quotaFiles map[string]bool
	quotaAll   bool

	fail failures

	path pathFailure
}

type failures struct {
	count  int
	code   int
	reason string
	after  time.Duration
}

type pathFailure struct {
	path, reason string
	code         int
	reads        bool
}

func (l *Limits) SetHierarchyLimits(children, depth int) {
	l.locked(func() { l.maxChildren, l.maxDepth = children, depth })
}

func (l *Limits) Hierarchy() (children, depth int) {
	l.locked(func() { children, depth = l.maxChildren, l.maxDepth })
	return children, depth
}

func (l *Limits) RefuseSignIn(on bool) { l.locked(func() { l.signInRefused = on }) }

func (l *Limits) SignInRefused() (refused bool) {
	l.locked(func() { refused = l.signInRefused })
	return refused
}

func (l *Limits) SetUploadLimitReached(on bool) { l.locked(func() { l.uploadLimit = on }) }

func (l *Limits) SetStorageFull(on bool) { l.locked(func() { l.storageFull = on }) }

func (l *Limits) RefuseUploadsOnChunks(on bool) { l.locked(func() { l.onChunks = on }) }

func (l *Limits) SetDownloadQuotaExceeded(on bool) { l.locked(func() { l.quotaAll = on }) }

func (l *Limits) SetFileDownloadQuotaExceeded(id string, on bool) {
	l.locked(func() {
		if l.quotaFiles == nil {
			l.quotaFiles = map[string]bool{}
		}
		l.quotaFiles[id] = on
	})
}

func (l *Limits) OverQuota(id string) (over bool) {
	l.locked(func() { over = l.quotaAll || l.quotaFiles[id] })
	return over
}

func (l *Limits) FailPath(path string, code int, reason string) {
	l.locked(func() { l.path = pathFailure{path: path, reason: reason, code: code, reads: true} })
}

func (l *Limits) FailChanges(path string, code int, reason string) {
	l.locked(func() { l.path = pathFailure{path: path, reason: reason, code: code} })
}

func (l *Limits) FailRequests(n, code int, reason string, after time.Duration) {
	l.locked(func() { l.fail = failures{count: n, code: code, reason: reason, after: after} })
}

func (l *Limits) locked(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f()
}

func WriteDownloadQuota(w http.ResponseWriter) {
	WriteError(w, http.StatusForbidden, "downloadQuotaExceeded", "The download quota for this file has been exceeded.")
}
