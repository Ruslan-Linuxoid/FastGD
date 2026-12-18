package roothelper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/mountcheck"
)

type request struct {
	Source string       `json:"source,omitempty"`
	Target string       `json:"target,omitempty"`
	Copy   *copyRequest `json:"copy,omitempty"`

	Switch *switchRequest `json:"switch,omitempty"`

	Over bool `json:"over,omitempty"`
}

type helper struct {
	log *slog.Logger

	pulseEvery time.Duration

	pulse   *pulse
	mountIn string

	mountPoint string

	sys kernel

	fileMode, dirMode uint32

	owner, ownerGroup int

	places approvals

	placesPath string

	watchLimit int

	fault func(step string) error

	binding *mountcheck.Bindings
}

func (h *helper) serve(conn io.ReadWriter) error {
	dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
	for {
		var req request
		err := dec.Decode(&req)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {

			err = fmt.Errorf("a request of the daemon: %w", err)
			if encErr := enc.Encode(reply{Error: err.Error()}); encErr != nil {
				err = errors.Join(err, encErr)
			}
			if c, ok := conn.(io.Closer); ok {
				_ = c.Close()
			}
			return err
		}
		h.pulse = newPulse(enc, h.pulseEvery)
		rep, err := h.answer(req)
		if err != nil {
			rep.Error, rep.Code = err.Error(), codeOf(err)
		}
		if err := enc.Encode(rep); err != nil {
			return fmt.Errorf("an answer to the daemon: %w", err)
		}
	}
}

func (h *helper) answer(req request) (reply, error) {
	if req.Switch != nil {
		return answerJournal(rootfiles.Journal{Path: rootfiles.JournalOf(h.placesPath), Places: h.placesPath}, *req.Switch)
	}
	if req.Copy == nil {
		return reply{}, h.do(req)
	}
	switch req.Copy.Op {
	case backupList, backupSum, backupPut:
		return h.backupStep(*req.Copy)
	case copyCheck:
		return h.answerCheck(*req.Copy)
	}
	p, seen, err := h.copyStep(*req.Copy)
	return reply{Path: p, Seen: seen}, err
}

func (h *helper) do(req request) error {
	if req.Source == "" {
		return h.unbind(req.Target)
	}
	return h.bindWith(req.Source, req.Target, req.Over)
}

func (h *helper) bindWith(source, target string, over bool) error {
	if err := h.approvedFor(target, opBind); err != nil {
		return err
	}
	mp, err := h.mountOf(source)
	if err != nil {
		return err
	}
	h.mountPoint = mp
	src, err := h.openSource(source)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	place, err := h.openPlace(target, over)
	if err != nil {
		return err
	}
	defer place.Close()
	defer h.binding.Add(target)()
	if err := h.at(StepBeforeMount); err != nil {
		return err
	}
	err = h.sys.mount(fdPath(src), fdPath(place))
	if errors.Is(err, unix.ENOENT) {

		_ = src.Close()
		if src, err = h.openSource(source); err != nil {
			return err
		}
		err = h.sys.mount(fdPath(src), fdPath(place))
	}
	if err != nil {
		return err
	}
	streamBound(h.log, h.placesPath, target)
	return nil
}

func fdPath(f *os.File) string { return "/proc/self/fd/" + strconv.Itoa(int(f.Fd())) }

func (h *helper) openSource(source string) (*os.File, error) {
	top, err := h.mountDev()
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	if !folderlist.Within(resolved, h.mountPoint) {
		return nil, fmt.Errorf("%s is not inside the mount of the daemon at %s", source, h.mountPoint)
	}
	if err := h.at(stepBeforeOpen); err != nil {
		return nil, err
	}
	fd, err := unix.Open(resolved, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	f := os.NewFile(uintptr(fd), resolved)
	var in unix.Stat_t
	if err := unix.Fstat(fd, &in); err != nil || in.Dev != top {
		f.Close()
		return nil, fmt.Errorf("%s is not a folder of the mount of the daemon", source)
	}
	return f, nil
}

func (h *helper) mountDev() (uint64, error) {
	var top unix.Stat_t
	if !h.isOurs(h.mountPoint) || unix.Stat(h.mountPoint, &top) != nil {
		return 0, fmt.Errorf("the mount of the daemon is not up at %s", h.mountPoint)
	}
	return top.Dev, nil
}

func (h *helper) unbind(target string) error {
	if h.isMountFolder(target) || !h.isOurs(target) {
		return fmt.Errorf("nothing of the daemon is mounted at %s", target)
	}
	top, err := h.mountDev()
	var st unix.Stat_t
	ownMount := err == nil && unix.Stat(target, &st) == nil && st.Dev == top
	if h.approvedFor(target, opBind) != nil && !ownMount {
		return fmt.Errorf("%s is neither a place approved for a stream nor a folder of the mount at %s", target,
			h.mountPoint)
	}
	return h.sys.unmount(target)
}

func (h *helper) isOurs(dir string) bool {
	types, err := h.sys.typesAt(dir)
	return err == nil && len(types) > 0 && types[len(types)-1] == mounttable.MountType
}

func (h *helper) mountOf(source string) (string, error) {
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return "", err
	}
	in := h.realIn()
	rel, err := filepath.Rel(in, resolved)
	first, _, _ := strings.Cut(rel, "/")
	if err != nil || !strings.HasPrefix(first, config.MountPrefix) {
		return "", fmt.Errorf("%s is not inside a mount folder of the daemon in %s", source, h.mountIn)
	}
	return filepath.Join(in, first), nil
}

func (h *helper) realIn() string {
	if in, err := filepath.EvalSymlinks(h.mountIn); err == nil {
		return in
	}
	return folderlist.PlaceOf(h.mountIn)
}

func (h *helper) isMountFolder(dir string) bool {
	dir = folderlist.PlaceOf(dir)
	return filepath.Dir(dir) == h.realIn() && strings.HasPrefix(filepath.Base(dir), config.MountPrefix)
}
