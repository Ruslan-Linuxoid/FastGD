package mountcommands

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"golang.org/x/sys/unix"
)

const keyRequest = "seal-key "

var ErrKeyThere = errors.New("the daemon has a key of sealed files already")

const keyThere = "there"

type KeyTaker interface {
	TakeKey(text string) (taken bool, err error)
}

func (s server) answerKey(conn net.Conn, daemon Syncer, text string) string {
	uid, err := peerUID(conn)
	switch {
	case err != nil:
		return fmt.Sprintf("error who gives the key is not told: %v", err)
	case uid != s.keyFrom:
		return fmt.Sprintf("error the key of sealed files comes from uid %d alone, not %d", s.keyFrom, uid)
	}
	taker, ok := daemon.(KeyTaker)
	if !ok {
		return "error this daemon takes no key"
	}
	switch taken, err := taker.TakeKey(text); {
	case err != nil:
		return fmt.Sprintf("error %v", err)
	case !taken:
		return keyThere
	}
	return "ok"
}

func peerUID(conn net.Conn) (uint32, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, errors.New("not a Unix socket")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}

func (c Client) GiveKey(text string) error {
	got, err := ask(Socket(c.CacheDir), keyRequest+text, AnswerWait)
	if err != nil {
		return err
	}
	switch got {
	case "ok":
		return nil
	case keyThere:
		return ErrKeyThere
	}
	return fmt.Errorf("the daemon did not take the key: %s", strings.TrimPrefix(got, "error "))
}
