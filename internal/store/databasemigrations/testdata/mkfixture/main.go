package main

import (
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/meta"
)

func main() {
	s, err := meta.Open(os.Args[1])
	must(err)
	must(s.SetState(meta.StateRootID, "root"))
	must(s.SetTop("root", time.Unix(0, 0)))
	at := time.Unix(1700000000, 0).UTC()
	must(s.PutItems([]meta.Item{
		{ID: "d1", Kind: meta.KindDir, Mime: "application/vnd.google-apps.folder", Name: "docs", Parent: "root",
			RExists: true, RName: "docs", RParent: "root", Mtime: at, RMtime: at},
		{ID: "f1", Kind: meta.KindFile, Mime: "text/plain", Name: "a.txt", Parent: "d1", Size: 5,
			MD5: "5d41402abc4b2a76b9719d911017c592", RMD5: "5d41402abc4b2a76b9719d911017c592", Version: 1, RVersion: 1,
			RExists: true, RName: "a.txt", RParent: "d1", Mtime: at, RMtime: at},
	}))
	must(s.Close())
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
