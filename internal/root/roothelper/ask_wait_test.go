package roothelper

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

func TestAHelperThatDoesNotAnswerFailsTheRequestAfterTheAskWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		h := connected(ours)
		defer func() { _ = h.Close() }()
		go func() {
			var req request
			_ = json.NewDecoder(theirs).Decode(&req)
		}()
		start := time.Now()
		err := h.Bind("/mnt/a", "/home/a")
		if !errors.Is(err, errNoAnswer) {
			t.Fatalf("the bind ended with %v, want no answer", err)
		}
		if waited := time.Since(start); waited != AskWait {
			t.Fatalf("it waited %v, want %v", waited, AskWait)
		}
		start = time.Now()
		if err := h.Unbind("/home/a"); !errors.Is(err, errNoAnswer) {
			t.Fatalf("the next request ended with %v, want the error of the cut one", err)
		}
		if waited := time.Since(start); waited != 0 {
			t.Fatalf("the next request waited %v", waited)
		}
		theirs.Close()
	})
}

func TestAnAnsweredRequestLeavesTheConnectionToTheHelperGood(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		h := connected(ours)
		defer func() { _ = h.Close() }()
		go func() {
			dec, enc := json.NewDecoder(theirs), json.NewEncoder(theirs)
			for {
				var req request
				if dec.Decode(&req) != nil {
					return
				}
				_ = enc.Encode(reply{})
			}
		}()
		for range 2 {
			if err := h.Bind("/mnt/a", "/home/a"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(AskWait)
		}
	})
}

func TestAHelperSilentInTheMiddleOfAPutFailsItAfterTheAskWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		h := connected(ours)
		defer func() { _ = h.Close() }()
		const words = 3
		go func() {
			var req request
			_ = json.NewDecoder(theirs).Decode(&req)
			enc := json.NewEncoder(theirs)
			for range words {
				time.Sleep(AskWait / 2)
				_ = enc.Encode(reply{Going: true})
			}
		}()
		start := time.Now()
		_, _, err := (&Copies{h}).Put(PutStep{Root: "/home/a", Rel: "big", Source: "/mnt/a", Dest: "big"})
		if !errors.Is(err, errNoAnswer) {
			t.Fatalf("the put ended with %v, want no answer", err)
		}
		if waited, want := time.Since(start), words*AskWait/2+AskWait; waited != want {
			t.Fatalf("it waited %v, want %v: AskWait past the last word", waited, want)
		}
		theirs.Close()
	})
}

func TestASlowReadOfACopyTellsTheHelperIsAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		h := &helper{pulse: newPulse(json.NewEncoder(ours), PulseEvery)}
		const reads, each = 10, 5 * time.Second
		go func() {
			_, _ = io.Copy(io.Discard, pulsing{&slowReader{left: reads, each: each}, pulseOf(copyRoot{h: h})})
			ours.Close()
		}()
		words, dec := 0, json.NewDecoder(theirs)
		for {
			var rep reply
			if dec.Decode(&rep) != nil {
				break
			}
			if rep.Going {
				words++
			}
		}
		if want := int(reads * each / PulseEvery); words != want {
			t.Fatalf("%d words of the helper over %v of reads, want %d", words, reads*each, want)
		}
	})
}

type slowReader struct {
	left int
	each time.Duration
}

func (r *slowReader) Read(b []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	r.left--
	time.Sleep(r.each)
	b[0] = 'x'
	return 1, nil
}
