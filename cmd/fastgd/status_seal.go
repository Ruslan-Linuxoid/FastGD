package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

const namedSealedOutside = 20

func printSealMarks(w io.Writer, st daemon.Status, ownApp bool) {
	if ownApp {
		fmt.Fprintln(w, "seal marks:   not seen: the daemon runs on an app key of your own (client_id_file), and "+
			"the marks to seal are of the key FastGD comes with; what it writes into a sealed folder goes open")
	}
	if st.DriveSealed {
		fmt.Fprintln(w, "sealed:       the whole of My Drive, every binding in it among it")
	}
	if !st.SealUnmarked.IsZero() {
		fmt.Fprintf(w, "unsealed:     a write was refused for the seal of a folder: it is marked to seal and the "+
			"daemon has no key of sealed files, or the file is sealed outside the folders marked to seal; "+
			"last at %s: %s\n", when(st.SealUnmarked), plain(st.UnmarkedPath))
	}
	if !st.SealInside.IsZero() {
		fmt.Fprintf(w, "not moved:    a folder was not moved across the border of a sealed folder, as inside it "+
			"lies the folder marked to seal %s: move that one apart, or take its mark off; last at %s\n",
			plain(st.InsidePath), when(st.SealInside))
	}
	if n := len(st.SealedOutside); n > 0 {
		count, named := strconv.Itoa(n), st.SealedOutside
		if n > namedSealedOutside {
			count, named = fmt.Sprintf("more than %d", namedSealedOutside), named[:namedSealedOutside]
		}
		fmt.Fprintf(w, "outside seal: %s files are sealed in Drive outside the folders marked to seal, and "+
			"stay sealed, as nothing opens them by itself: %s\n", count, plain(strings.Join(named, ", ")))
	}
}
