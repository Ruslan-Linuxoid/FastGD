package encryption

import (
	"testing"
	"time"
)

func TestARefusalIsToldOnceInAWhile(t *testing.T) {
	t.Parallel()
	var r refusals
	key := refusal{folder: "f", kind: "seal"}
	now := time.Unix(0, 0)
	if tell, _ := r.tell(key, now); !tell {
		t.Fatal("the first refusal is not told")
	}
	for range 3 {
		if tell, _ := r.tell(key, now); tell {
			t.Fatal("a refusal within the ten minutes is told")
		}
	}
	if tell, _ := r.tell(refusal{folder: "f", kind: "seal-inside"}, now); !tell {
		t.Fatal("a refusal of another kind in the folder is not told")
	}
	if tell, repeats := r.tell(key, now.Add(refusalEvery)); !tell || repeats != 3 {
		t.Errorf("after ten minutes the refusal is told %v with %d repeats, want told with 3", tell, repeats)
	}
}
