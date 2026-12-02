package main

// The tablet's frontlight and the clock in the top bar.
// Light: the kernel's backlight class; on the Paper Pro /sys/class/backlight/rm_frontlight (0..2047,
// remarkable.guide). The helper runs as root on the tablet, so it writes the level itself. xochitl's own
// light setting is not told; it sets its level again when it changes the light itself.
// Clock: the time in the settings file's zone ("tz", e.g. "Europe/Berlin"), else the tablet's own;
// sent once a minute, on the minute.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zones without the tablet's zoneinfo
)

func backlightRoot() string {
	if p := os.Getenv("T3PAPER_BACKLIGHT"); p != "" {
		return p
	}
	return "/sys/class/backlight"
}

// lightDir: the frontlight device, rm_frontlight first; "" when the device has none (the PC emulator).
func lightDir() string {
	dirs, _ := filepath.Glob(filepath.Join(backlightRoot(), "*"))
	sort.SliceStable(dirs, func(i, j int) bool {
		return strings.Contains(dirs[i], "frontlight") && !strings.Contains(dirs[j], "frontlight")
	})
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "max_brightness")); err == nil {
			return d
		}
	}
	return ""
}

func readInt(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

type lightState struct {
	Available bool `json:"available"`
	Percent   int  `json:"percent"`
}

func readLight() lightState {
	d := lightDir()
	if d == "" {
		return lightState{}
	}
	top, err := readInt(filepath.Join(d, "max_brightness"))
	if err != nil || top <= 0 {
		return lightState{}
	}
	cur, err := readInt(filepath.Join(d, "brightness"))
	if err != nil {
		return lightState{}
	}
	return lightState{Available: true, Percent: int(math.Round(float64(cur) * 100 / float64(top)))}
}

func setLight(percent int) (lightState, error) {
	d := lightDir()
	if d == "" {
		return lightState{}, fmt.Errorf("this device has no frontlight")
	}
	top, err := readInt(filepath.Join(d, "max_brightness"))
	if err != nil || top <= 0 {
		return lightState{}, fmt.Errorf("frontlight: no maximum")
	}
	percent = min(100, max(0, percent))
	level := int(math.Round(float64(percent) * float64(top) / 100))
	if err := os.WriteFile(filepath.Join(d, "brightness"), []byte(strconv.Itoa(level)), 0); err != nil {
		return lightState{}, fmt.Errorf("frontlight: %v", err)
	}
	return readLight(), nil
}

func clockZone(name string) *time.Location {
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.Local
}

func clockView(t time.Time, loc *time.Location) map[string]string {
	t = t.In(loc)
	return map[string]string{"time": t.Format("15:04"), "date": t.Format("Mon 2 Jan")}
}

// runClock sends the time now and then on every minute until quit closes.
func (a *app) runClock(loc *time.Location, quit <-chan struct{}) {
	for {
		now := time.Now()
		if !idle.Load() { // paused: the clock stops too (idle.go)
			a.emit(outClock, clockView(now, loc), false)
		}
		select {
		case <-quit:
			return
		case <-time.After(now.Truncate(time.Minute).Add(time.Minute + 200*time.Millisecond).Sub(now)):
		}
	}
}
