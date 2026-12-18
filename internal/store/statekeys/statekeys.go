package statekeys

import "database/sql/driver"

type Key struct{ name string }

func (k Key) String() string { return k.name }

func (k Key) Value() (driver.Value, error) { return k.name, nil }

type Prefix struct{ name string }

func (p Prefix) Of(id string) Key { return Key{p.name + id} }

func (p Prefix) String() string { return p.name }

var (
	Email = Key{"account_email"}

	RootID = Key{"root_id"}

	ChangesToken = Key{"changes_token"}

	Loaded = Key{"initial_load_done"}

	LastPoll = Key{"last_poll"}

	Fields = Key{"fields"}

	SharedChanges = Key{"shared_changes"}

	NameRules = Key{"name_rules"}
)

var (
	Undone = Key{"undone"}

	Discarded = Key{"discarded"}

	RestoreFrom = Key{"restore_from"}

	HoleUnit = Key{"hole_unit"}
)

var (
	UploadsRefused = Key{"uploads_refused"}

	DownloadRefused = Key{"download_refused"}

	AbuseRefused = Key{"abuse_refused"}

	CacheLimit = Key{"cache_limit"}

	ReadOnly = Key{"read_only"}

	LoginNeeded = Key{"login_needed"}

	Quota = Key{"quota"}
)

var (
	SealRefused = Key{"seal_refused"}

	SealUnmarked = Key{"seal_unmarked"}

	SealInside = Key{"seal_inside"}

	SealLeft = Key{"seal_left"}

	SealSwitch = Key{"seal_switch"}

	SealPurge = Key{"seal_purge"}

	SealMarkGen = Key{"seal_mark_gen"}

	Machine = Key{"machine_id"}
)

var (
	KeptRevision = Prefix{"kept_revision:"}

	Swapped = Prefix{"swapped:"}

	SwapWait = Prefix{"swapwait:"}

	RestoreMade = Prefix{"restore_made:"}
)
