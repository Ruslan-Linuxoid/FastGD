package statekeys_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestTheKeysKeepTheirNamesInTheDatabase(t *testing.T) {
	t.Parallel()
	keys := map[statekeys.Key]string{
		statekeys.Email: "account_email", statekeys.RootID: "root_id", statekeys.ChangesToken: "changes_token",
		statekeys.Loaded: "initial_load_done", statekeys.LastPoll: "last_poll", statekeys.Fields: "fields",
		statekeys.SharedChanges: "shared_changes",
		statekeys.NameRules:     "name_rules", statekeys.Undone: "undone", statekeys.Discarded: "discarded",
		statekeys.RestoreFrom: "restore_from", statekeys.HoleUnit: "hole_unit",
		statekeys.UploadsRefused:  "uploads_refused",
		statekeys.DownloadRefused: "download_refused", statekeys.AbuseRefused: "abuse_refused",
		statekeys.CacheLimit: "cache_limit", statekeys.LoginNeeded: "login_needed", statekeys.Quota: "quota",
		statekeys.SealRefused: "seal_refused", statekeys.SealUnmarked: "seal_unmarked",
		statekeys.SealInside: "seal_inside", statekeys.SealLeft: "seal_left", statekeys.SealSwitch: "seal_switch",
		statekeys.SealPurge: "seal_purge", statekeys.SealMarkGen: "seal_mark_gen", statekeys.Machine: "machine_id",
	}
	if len(keys) != 26 {
		t.Fatalf("%d keys are distinct, want 26", len(keys))
	}
	for k, want := range keys {
		if k.String() != want {
			t.Errorf("a key is %q in the database, want %q", k, want)
		}
	}
	prefixes := map[statekeys.Prefix]string{
		statekeys.KeptRevision: "kept_revision:", statekeys.Swapped: "swapped:", statekeys.SwapWait: "swapwait:",
		statekeys.RestoreMade: "restore_made:",
	}
	for p, want := range prefixes {
		if p.String() != want || p.Of("id").String() != want+"id" {
			t.Errorf("a family of keys starts with %q, its key of id is %q; want %q", p, p.Of("id"), want)
		}
	}
}
