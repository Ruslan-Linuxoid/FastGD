package roothelper

import "time"

type CopyStep struct {
	Op                     string
	Root, Rel, Source, MD5 string
	Mtime                  time.Time
	ReadOnly, Replace      bool

	Check bool

	Dir bool

	Left *LocalEntry
}

const (
	StepFile = copyFile
	StepDir  = copyDir
	StepMode = copyMode
	StepDel  = copyDel
)

type PutStep struct {
	Root, Rel, Source, Dest string
	Dir, Replace            bool
}
