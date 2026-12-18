package roothelper

import "testing"

func TestTheNamesOfTheHelperAreItsOwnAlone(t *testing.T) {
	t.Parallel()
	for rel, want := range map[string]bool{
		".fastgd-ABCDEFGH2345": true, "a/b/.fastgd-ZZZZ7777AAAA": true, ".fastgd-gone-12-345": true,
		".fastgd-ABCDEFGH234": false, ".fastgd-ABCDEFGH23456": false, ".fastgd-abcdefgh2345": false,
		".fastgd-ABCDEFGH2340": false, ".fastgd-ABCDEFGH2341": false, ".fastgd-ABCDEFGH2348": false,
		".fastgd-ABCDEFGH2349": false, ".fastgd-notes.txt": false, ".fastgd-gone-12": false,
		".fastgd-gone-a-1": false, ".fastgd-gone-1-2.txt": false, ".fastgd-ABCDEFGH2345/a.txt": false,
	} {
		if got := Temp(rel); got != want {
			t.Errorf("Temp(%q) = %v, want %v", rel, got, want)
		}
	}
}
