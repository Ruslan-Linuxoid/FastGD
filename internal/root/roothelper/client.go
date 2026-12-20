package roothelper

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/volume"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"
)

const (
	HelperFD = 3
	CopyFD   = 4
	WatchFD  = 5
)

type Helper struct {
	mu   sync.Mutex
	conn helperConn
	enc  *json.Encoder
	dec  *json.Decoder

	wait time.Duration

	lost error

	copies *Helper

	watches *Watches

	Volume *volume.Client
}

func StartHelperTo(log *slog.Logger, out *os.File, prog string, args ...string) (*Helper, error) {
	var ours, theirs []*os.File
	defer func() {
		for _, f := range theirs {
			f.Close()
		}
	}()
	for range 3 {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
		if err != nil {
			closeAll(ours)
			return nil, err
		}

		if err := syscall.SetNonblock(fds[0], true); err != nil {
			closeAll(ours)
			_ = syscall.Close(fds[0])
			_ = syscall.Close(fds[1])
			return nil, err
		}
		ours = append(ours, os.NewFile(uintptr(fds[0]), "helper"))
		theirs = append(theirs, os.NewFile(uintptr(fds[1]), "daemon"))
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		closeAll(ours)
		return nil, err
	}
	theirs = append(theirs, os.NewFile(uintptr(fds[1]), "daemon"))
	ours = append(ours, os.NewFile(uintptr(fds[0]), "volume"))

	cmd := exec.Command(prog, args...)
	cmd.ExtraFiles = theirs
	cmd.Stdout, cmd.Stderr = os.Stderr, out
	if err := cmd.Start(); err != nil {
		closeAll(ours)
		return nil, fmt.Errorf("start the helper: %w", err)
	}
	go func() {

		if err := cmd.Wait(); err != nil {
			log.Error("the helper ended", "err", err)
		}
	}()
	h := connected(ours[0])
	h.copies = connected(ours[1])
	h.watches = newWatches(ours[2])
	h.Volume = volume.NewClient(ours[3])
	return h, nil
}

func connected(conn helperConn) *Helper {
	return &Helper{conn: conn, enc: json.NewEncoder(conn), dec: json.NewDecoder(conn), wait: AskWait}
}

func closeAll(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func (h *Helper) Copies() *Copies { return &Copies{h.copies} }

func (h *Helper) Watches() *Watches { return h.watches }

type Copies struct{ h *Helper }

func (c *Copies) Check(root, source string) (int64, string, error) {
	rep, err := c.ask(copyRequest{Op: copyCheck, Root: root, Rel: ".", Source: source})
	return rep.Free, rep.Path, err
}

func (c *Copies) List(root, source string) ([]LocalEntry, error) {
	rep, err := c.ask(copyRequest{Op: backupList, Root: root, Rel: ".", Source: source})
	return rep.Entries, err
}

func (c *Copies) Sum(root, source, rel string) (string, error) {
	rep, err := c.ask(copyRequest{Op: backupSum, Root: root, Rel: rel, Source: source})
	return rep.MD5, err
}

func (c *Copies) SumOf(source string) (string, error) {
	rep, err := c.ask(copyRequest{Op: sourceSum, Source: source})
	return rep.MD5, err
}

func (c *Copies) Put(req PutStep) (to, sum string, err error) {
	rep, err := c.ask(copyRequest{Op: backupPut, Root: req.Root, Rel: req.Rel,
		Source: req.Source, Dest: req.Dest, Dir: req.Dir, Replace: req.Replace})
	return rep.Path, rep.MD5, err
}

func (c *Copies) Step(req CopyStep) (string, error) {
	rep, err := c.step(req)
	return rep.Path, err
}

func (c *Copies) PlaceFile(req CopyStep) (LocalEntry, error) {
	rep, err := c.step(req)
	if err == nil && rep.Seen == nil {
		err = fmt.Errorf("the helper told no file of the copy of %s", req.Rel)
	}
	if err != nil {
		return LocalEntry{}, err
	}
	return *rep.Seen, nil
}

func (c *Copies) ask(req copyRequest) (reply, error) { return c.h.askFor(request{Copy: &req}) }

func (c *Copies) step(req CopyStep) (reply, error) {
	return c.ask(copyRequest{Op: req.Op, Root: req.Root, Rel: req.Rel, Source: req.Source,
		MD5: req.MD5, Check: req.Check, Mtime: req.Mtime.UnixNano(), ReadOnly: req.ReadOnly, Replace: req.Replace,
		Dir: req.Dir, Left: req.Left})
}

func (h *Helper) Bind(source, target string) error {
	return h.ask(request{Source: source, Target: target})
}

func (h *Helper) BindOver(source, target string) error {
	return h.ask(request{Source: source, Target: target, Over: true})
}

func (h *Helper) Unbind(target string) error { return h.ask(request{Target: target}) }

func (h *Helper) SwitchStep(target, step string) error {
	return h.ask(request{Switch: &switchRequest{Op: switchStep, Target: target, Step: step}})
}

func (h *Helper) SwitchDone(target string, to folderlist.Mode) error {
	return h.ask(request{Switch: &switchRequest{Op: switchDone, Target: target, To: to}})
}

func (h *Helper) Switches() ([]rootfiles.Switch, error) {
	rep, err := h.askFor(request{Switch: &switchRequest{Op: switchList}})
	return rep.Switches, err
}

func (h *Helper) Close() error {
	if h.copies != nil {
		_ = h.copies.conn.Close()
	}
	if h.watches != nil {
		h.watches.close()
	}
	return h.conn.Close()
}

const eventsHeld = 64

type Watches struct {
	conn   *os.File
	mu     sync.Mutex
	enc    *json.Encoder
	events chan WatchEvent

	done      chan struct{}
	closeOnce sync.Once
}

func newWatches(conn *os.File) *Watches {
	w := &Watches{conn: conn, enc: json.NewEncoder(conn), events: make(chan WatchEvent, eventsHeld),
		done: make(chan struct{})}
	go func() {
		defer close(w.events)
		dec := json.NewDecoder(conn)
		for {
			var ev WatchEvent
			if dec.Decode(&ev) != nil {
				return
			}
			select {
			case w.events <- ev:
			case <-w.done:
				return
			}
		}
	}()
	return w
}

func (w *Watches) Set(roots []WatchRoot) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.enc.Encode(watch.Request{Roots: roots}); err != nil {
		return fmt.Errorf("the helper: %w", err)
	}
	return nil
}

func (w *Watches) Events() <-chan WatchEvent { return w.events }

func (w *Watches) close() {
	w.closeOnce.Do(func() { close(w.done) })
	_ = w.conn.Close()
}
