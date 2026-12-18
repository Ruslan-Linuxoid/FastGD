package driveemulator

import (
	"math/rand/v2"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/refusals"
)

type state struct {
	revisionLog
	disk
	usage
	serving
	downloads
	uploadState
	sessionState
	parts

	faults faults

	mu    sync.Mutex
	clock clock.Clock
	rng   *rand.Rand
	root  string
	files map[string]*File

	order []string

	changes  []change
	requests []Request

	parentless Parentless

	pageMax int

	Limits *refusals.Limits
}

type revisionLog struct {
	revs     map[string][]*revision
	revCount int
}

type disk struct {
	contentDir string
	mappedMu   sync.Mutex
	mapped     map[*byte]bool
}

type usage struct {
	quotaLimit, quotaUsage int64
	filesUsage, trashUsage int64
}

type serving struct {
	mux       *http.ServeMux
	offline   atomic.Bool
	listPages int
}

type downloads struct {
	mediaDelay atomic.Int64

	mediaRate atomic.Int64
	mediaLink link

	mediaFault    int
	mediaFaultWhy string

	cutMedia cuts

	stallAfter int
}

type uploadState struct {
	corrupt     int
	loseAnswers int

	noUploadMD5 bool

	wholeSums int

	hold       *holding
	waiting    int
	maxWaiting int

	reserved map[string]bool
	nextIDs  []string

	cutSimples cuts
}

type sessionState struct {
	sessions map[string]*session

	uploadLink link

	uploadPace atomic.Pointer[uploadPace]

	cutChunks cuts
}

type parts struct {
	Items *items

	store *store

	API *api

	Media *media

	Uploads *uploads

	Sessions *resumable
}

type (
	items     struct{ *state }
	store     struct{ *state }
	api       struct{ *state }
	media     struct{ *state }
	uploads   struct{ *state }
	resumable struct{ *state }
)
