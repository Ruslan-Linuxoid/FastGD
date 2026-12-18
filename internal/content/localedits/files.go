package localedits

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/workcopy"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
)

type Local = workcopy.Local

type Files struct {
	*edits
	*takeUps

	Keeper   *editstate.Keeper
	Bases    *Bases
	Changes  *Changes
	Recorder *Recorder
}

type takeUps struct {
	*edits

	keeper *editstate.Keeper
	work   *workcopy.Copies
	basis  *Bases
}

type Bases struct {
	*edits
	bases

	keeper  *editstate.Keeper
	changes *Changes
	work    *workcopy.Copies
}

type Changes struct {
	*edits

	keeper *editstate.Keeper
	basis  *Bases
	work   *workcopy.Copies
}

type Recorder struct {
	*edits

	keeper  *editstate.Keeper
	takeUps *takeUps
	basis   *Bases
	changes *Changes
	work    *workcopy.Copies
}
