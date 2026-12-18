package driveerrors

import (
	"errors"
	"fmt"
	"syscall"
)

var ErrNotFound = errors.New("no such item")

var ErrNoRevision = errors.New("no such revision")

var ErrRevisionRefused = errors.New("Drive refuses the account the revision")

var ErrRedirectAway = errors.New("an answer redirects to an address the request may not go to")

var ErrExists = errors.New("an item with this fileId exists")

var ErrSessionGone = errors.New("the upload session is gone")

var ErrSessionRefused = fmt.Errorf("%w: Drive refused a chunk for good", ErrSessionGone)

var ErrCut = errors.New("connection cut in the middle of the body")

var ErrStalled = errors.New("the body of the answer went silent")

var ErrSessionNotOfDrive = fmt.Errorf("%w: the session address is not one of Drive", ErrSessionGone)

var ErrBadID = errors.New("an answer holds")

var ErrPaced = errors.New("the call found no turn among the calls to Drive in the time it waits")

var ErrReadOnly = fmt.Errorf("the daemon runs read-only, start it with --write to allow changes: %w", syscall.EROFS)
