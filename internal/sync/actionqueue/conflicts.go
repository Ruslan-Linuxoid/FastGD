package actionqueue

type clash uint8

const (
	apart clash = iota
	nested
	same
)

type pair struct {
	a, b Kind
	how  clash
}

var pairs = []pair{
	{Read, Evict, nested}, {Read, FirstWrite, nested}, {Read, Apply, nested},
	{Evict, Invalidate, nested}, {Evict, FirstWrite, nested},
	{Check, Evict, nested}, {Check, Invalidate, nested}, {Check, FirstWrite, nested},
	{Download, Evict, nested}, {Download, Invalidate, nested}, {Download, FirstWrite, nested},
	{FirstWrite, Apply, nested},
	{Write, Record, nested}, {Record, Apply, nested},
	{Upload, Upload, nested}, {Upload, Conflict, nested}, {Conflict, Conflict, nested}, {Purge, Purge, nested},
	{Apply, Apply, nested}, {Apply, ReadAnew, nested}, {ReadAnew, ReadAnew, nested},
	{SealMark, SealMark, nested}, {SealMark, Reseal, nested}, {SealMark, Name, nested}, {SealMark, Apply, nested},
	{Name, Name, same}, {Name, ToStream, nested}, {Name, Apply, nested},
	{MountChange, MountChange, nested}, {MountChange, Tick, nested}, {MountChange, CopyPass, nested},
	{MountChange, ToStream, nested}, {MountChange, SealMark, nested},
	{Tick, CopyPass, nested}, {Tick, ToStream, nested},
	{ToStream, Write, nested}, {ToStream, FirstWrite, nested},
	{ToStream, Upload, nested},
	{leaseOpen, Evict, nested},
	{leaseSending, Upload, nested}, {leaseSending, Conflict, nested},
}

var table = func() [allKinds][allKinds]clash {
	var t [allKinds][allKinds]clash
	for _, p := range pairs {
		t[p.a][p.b], t[p.b][p.a] = p.how, p.how
	}
	return t
}()

func clashes(a Kind, oa []Object, b Kind, ob []Object) bool {
	how := table[a][b]
	if how == apart {
		return false
	}
	for _, x := range oa {
		for _, y := range ob {
			if overlap(x, y, how == same) {
				return true
			}
		}
	}
	return false
}
