package watch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

const retryFirst = 5 * time.Second

func Serve(host Host, paths mountcheck.Paths, conn io.ReadWriter, log *slog.Logger) error {
	return serve(host, paths, conn, log, retryFirst)
}

const retryGrows = 2

func serve(host Host, paths mountcheck.Paths, conn io.ReadWriter, log *slog.Logger, first time.Duration) error {
	reqs, ended := requests(conn)
	enc := json.NewEncoder(conn)
	made := func() (*watcher, func(), error) { return newWatcher(host, conn, openMountTable(), paths, log) }
	w, stop, err := made()
	pause := first
	var retry <-chan time.Time
	if err != nil {
		retry = unwatched(log, err, pause)
	}
	var roots []Root
	for {
		select {
		case req, ok := <-reqs:
			if !ok {
				if w != nil {
					stop()
				}
				return <-ended
			}
			roots = req.Roots
			if w != nil {
				w.set(host, roots)
				continue
			}
			tellUnwatched(enc, roots, err)
		case <-retry:
			pause = min(retryGrows*pause, BackupEvery)
			if w, stop, err = made(); err != nil {
				retry = unwatched(log, err, pause)
				continue
			}
			retry = nil
			log.Info("the places of backups are watched again")
			w.set(host, roots)
		}
	}
}

func tellUnwatched(enc *json.Encoder, roots []Root, err error) {
	for _, wr := range roots {
		if failed := enc.Encode(Event{Root: wr.Root, Error: withHint(err)}); failed != nil {
			return
		}
	}
}

func requests(conn io.Reader) (reqs <-chan Request, ended <-chan error) {
	r, e := make(chan Request), make(chan error, 1)
	go func() {
		defer close(r)
		dec := json.NewDecoder(conn)
		for {
			var req Request
			err := dec.Decode(&req)
			if errors.Is(err, io.EOF) {
				e <- nil
				return
			}
			if err != nil {
				e <- fmt.Errorf("a request of the daemon: %w", err)
				return
			}
			r <- req
		}
	}()
	return r, e
}

func unwatched(log *slog.Logger, err error, pause time.Duration) <-chan time.Time {
	log.Error(fmt.Sprintf("the places of backups are not watched: %s; they go to Drive with the pass every %v, "+
		"and the watch is made again in %v", withHint(err), BackupEvery, pause))
	return clock.Real{}.After(pause)
}

func withHint(err error) string {
	if errors.Is(err, unix.EMFILE) {
		return err.Error() + " (raise the limit of inotify instances of a user: " +
			"sysctl fs.inotify.max_user_instances=1024)"
	}
	return err.Error()
}
