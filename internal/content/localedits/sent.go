package localedits

import (
	"fmt"
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const (
	againAfter = 2 * time.Second

	sameContentFor = 10 * time.Minute
)

type sent struct {
	at   time.Time
	size int64
	md5  string
	hash uint64
}

func (m *Recorder) Record(st *editstate.State, up editstate.Upload) error {
	out, err := m.record(st, up)
	it := up.Item
	if out != outKept && !up.Same {
		m.noteSent(it.Ino, up.Size, up.SentMD5, up.SentHash)
	}
	switch {
	case out != outCleaned:
	case up.Same:
		m.opt.Log.Info("the content written is the one Drive took a short while ago: it is not uploaded again",
			"id", it.ID, "name", it.Name, "within", sameContentFor)
	default:
		m.opt.Log.Info("uploaded", "id", it.ID, "name", it.Name, "size", up.Size)
		if m.opt.Quota != nil {
			m.opt.Quota.SetStale(true)
		}
	}
	return err
}

func (m *Recorder) RecordPending(it stored.Item) (stored.Item, error) {
	st := m.keeper.StateIf(it.Ino)
	if st == nil {
		return it, nil
	}
	unrecorded := st.Pending()
	if unrecorded == nil {
		return it, nil
	}
	if err := m.Record(st, *unrecorded); err != nil {
		return it, err
	}
	return m.opt.Store.ByIno(it.Ino)
}

func (m *Recorder) KeepSent(it stored.Item) (bool, error) {
	last, ok := m.sentStill(it)
	if !ok {
		return false, nil
	}
	st, gen, size, _ := m.keeper.Snap(it)
	if size != last.size {
		return false, nil
	}

	if err := m.syncContent(it.ID, diskio.Background); err != nil {
		return false, err
	}
	if sum, err := hashOf(m.opt.Disk.Path(it.ID), size); err != nil || sum != last.hash {
		return false, err
	}
	err := m.Record(st, editstate.Upload{Item: it, Gen: gen, Size: size, SentMD5: it.MD5,
		SentMeta: stored.Sent{Name: it.RName, Parent: it.RParent, Trashed: it.RTrashed, Mtime: it.RMtime},
		Remote: stored.Remote{MD5: it.MD5, Version: it.Version, Mime: it.Mime, Rev: it.Rev, SealSize: it.SealSize,
			OpenMD5: it.OpenMD5}, Same: true})
	return err == nil, err
}

func (e *edits) noteSent(ino stored.Ino, size int64, md5 string, hash uint64) {
	now := e.opt.Clock.Now()
	e.sentMu.Lock()
	defer e.sentMu.Unlock()
	for other, s := range e.sent {
		if now.Sub(s.at) > sameContentFor {
			delete(e.sent, other)
		}
	}
	e.sent[ino] = sent{at: now, size: size, md5: md5, hash: hash}
}

func (e *edits) lastSent(ino stored.Ino) (sent, bool) {
	e.sentMu.Lock()
	defer e.sentMu.Unlock()
	s, ok := e.sent[ino]
	return s, ok
}

func (e *edits) uploadDue(ino stored.Ino) time.Time {
	now := e.opt.Clock.Now()

	if s, ok := e.lastSent(ino); ok && !s.at.After(now) && s.at.Add(againAfter).After(now) {
		return s.at.Add(againAfter)
	}
	return now
}

func (e *edits) sentStill(it stored.Item) (sent, bool) {
	last, ok := e.lastSent(it.Ino)
	return last, ok && last.hash != 0 && it.RExists && it.Base <= 0 && it.RMD5 == it.MD5 && last.md5 == it.MD5 &&
		e.opt.Clock.Now().Sub(last.at) < sameContentFor
}

func hashOf(path string, size int64) (uint64, error) {
	fd, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("XXH64 of the local content: %w", err)
	}
	defer fd.Close()
	return localcontent.Hash(fd, size)
}
