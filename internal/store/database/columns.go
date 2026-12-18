package database

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type itemColumn struct {
	name string

	drive bool

	at func(it *stored.Item) any
}

var itemColumns = []itemColumn{
	{"ino", false, func(it *stored.Item) any { return &it.Ino }},
	{"id", false, func(it *stored.Item) any { return &it.ID }},
	{"kind", false, func(it *stored.Item) any { return &it.Kind }},
	{"mime", true, func(it *stored.Item) any { return &it.Mime }},
	{"name", false, func(it *stored.Item) any { return &it.Name }},
	{"parent", false, func(it *stored.Item) any { return &it.Parent }},
	{"dname", false, nil},
	{"trashed", false, func(it *stored.Item) any { return &it.Trashed }},
	{"size", false, func(it *stored.Item) any { return &it.Size }},
	{"md5", true, func(it *stored.Item) any { return &it.MD5 }},
	{"version", true, func(it *stored.Item) any { return &it.Version }},
	{"mtime", false, func(it *stored.Item) any { return (*dbTime)(&it.Mtime) }},
	{"ctime", false, func(it *stored.Item) any { return (*dbTime)(&it.Ctime) }},
	{"r_exists", true, func(it *stored.Item) any { return &it.RExists }},
	{"dirty", false, func(it *stored.Item) any { return &it.Dirty }},
	{"r_md5", true, func(it *stored.Item) any { return &it.RMD5 }},
	{"r_version", true, func(it *stored.Item) any { return &it.RVersion }},
	{"content_gen", false, func(it *stored.Item) any { return &it.Gen }},
	{"upload_after", false, func(it *stored.Item) any { return (*dbTime)(&it.UploadAfter) }},
	{"meta_dirty", false, func(it *stored.Item) any { return &it.MetaDirty }},
	{"r_name", true, func(it *stored.Item) any { return &it.RName }},
	{"r_parent", true, func(it *stored.Item) any { return &it.RParent }},
	{"r_trashed", true, func(it *stored.Item) any { return &it.RTrashed }},
	{"r_mtime", true, func(it *stored.Item) any { return (*dbTime)(&it.RMtime) }},
	{"target", false, func(it *stored.Item) any { return &it.ShortcutTarget }},
	{"denied", true, func(it *stored.Item) any { return &it.Denied }},
	{"base", false, func(it *stored.Item) any { return &it.Base }},
	{"base_tail", false, func(it *stored.Item) any { return &it.BaseTail }},
	{"create_tried", true, func(it *stored.Item) any { return &it.CreateTried }},
	{"rev", true, func(it *stored.Item) any { return &it.Rev }},
	{"lost", false, func(it *stored.Item) any { return &it.Lost }},
	{"service", false, func(it *stored.Item) any { return &it.Service }},
	{"shared", true, func(it *stored.Item) any { return &it.Shared }},
	{"seal_size", true, func(it *stored.Item) any { return &it.SealSize }},
	{"not_mine", true, func(it *stored.Item) any { return &it.NotMine }},
	{"open_md5", true, func(it *stored.Item) any { return &it.OpenMD5 }},
	{"sealed_folder", true, func(it *stored.Item) any { return &it.SealedFolder }},
	{"reseal_only", false, func(it *stored.Item) any { return &it.ResealOnly }},
	{"note_for", false, nil},
	{"shown_as", false, func(it *stored.Item) any { return &it.ShownAs }},
}

func columnNames(drive bool) string {
	var names []string
	for _, c := range itemColumns {
		if c.drive || !drive {
			names = append(names, c.name)
		}
	}
	return strings.Join(names, ", ")
}

func driveValues(it stored.Item) []any {
	var out []any
	for _, c := range itemColumns {
		if c.drive {
			out = append(out, c.at(&it))
		}
	}
	return out
}

type dbTime time.Time

func (t *dbTime) Scan(v any) error {
	n, ok := v.(int64)
	if !ok {
		return fmt.Errorf("a time of the database is %T, not a number", v)
	}
	*t = dbTime(stamps.FromNanos(n))
	return nil
}

func (t dbTime) Value() (driver.Value, error) { return stamps.Nanos(time.Time(t)), nil }
