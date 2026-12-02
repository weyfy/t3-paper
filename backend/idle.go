package main

// Idle pause, for the battery: the screen sends inIdle {idle: true} after ten minutes without a touch
// (ui/main.qml, idleMinutes). From then on the helper fetches nothing, the inactive servers are not polled
// and the clock stops, so Wi-Fi and the e-ink panel rest. The next touch sends {idle: false}: the open page
// is fetched at once. The terminal page is never paused (its stream is the point of that page).

import (
	"sync/atomic"
	"time"
)

var idle atomic.Bool

func (a *app) setIdle(on bool) {
	if idle.Swap(on) == on || on {
		return
	}
	a.emit(outClock, clockView(time.Now(), clockZone(a.tz)), false)
	a.emit(outLight, readLight(), false)
	a.poke()
}
