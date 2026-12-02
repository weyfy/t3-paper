package main

import (
	"testing"
	"time"
)

// While paused the loop must not fetch: this app has no client, so a fetch would panic.
func TestIdleLoopFetchesNothing(t *testing.T) {
	defer idle.Store(false)
	a := newApp(nil, func(uint32, any) {})
	a.handle(inIdle, `{"idle":true}`)
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() { a.loop(quit); close(done) }()
	a.poke() // a stray poke (an action finishing) must not fetch either
	time.Sleep(100 * time.Millisecond)
	close(quit)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("loop did not stop")
	}
}

func TestIdleResumeFetchesNow(t *testing.T) {
	defer idle.Store(false)
	var types []uint32
	a := newApp(nil, func(typ uint32, _ any) { types = append(types, typ) })
	a.handle(inIdle, `{"idle":true}`)
	select {
	case <-a.wake:
		t.Fatal("pausing must not wake the loop")
	default:
	}
	a.shellAt = time.Now()
	a.handle(inIdle, `{"idle":false}`)
	select {
	case <-a.wake:
	default:
		t.Fatal("resuming must wake the loop")
	}
	// The chat list tabs fetch their own short list on the wake; the whole list
	// (8 MB on a busy server) stays cached until it ages out.
	if a.shellAt.IsZero() {
		t.Fatal("resuming must keep the cached whole chat list")
	}
	if len(types) == 0 || types[0] != outClock {
		t.Fatalf("resuming must send the clock first, sent %v", types)
	}
	a.handle(inIdle, `{"idle":false}`) // already awake: nothing
	select {
	case <-a.wake:
		t.Fatal("a second resume must not wake the loop")
	default:
	}
}
