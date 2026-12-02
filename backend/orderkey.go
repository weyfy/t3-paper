package main

// Order keys for dragged chats, ported from T3's client (assets/threadSort-*.js, version 0.0.42):
// strings over a–z, compared as plain strings; a valid key never ends in "a", so there is always
// room for another key before it.

import (
	"math"
	"strings"
)

const keyAlphabet = "abcdefghijklmnopqrstuvwxyz"

func validKey(k string) bool {
	if k == "" || k[len(k)-1] == 'a' {
		return false
	}
	for _, c := range k {
		if !strings.ContainsRune(keyAlphabet, c) {
			return false
		}
	}
	return true
}

func keyAt(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// keyMidpoint: a key strictly between lo and hi ("" means open end); T3's pinOrderMidpoint.
func keyMidpoint(lo, hi string) string {
	if hi != "" {
		n := 0
		for {
			c := keyAt(lo, n)
			if c == 0 {
				c = 'a'
			}
			if c != keyAt(hi, n) {
				break
			}
			n++
		}
		if n > 0 {
			rest := ""
			if n < len(lo) {
				rest = lo[n:]
			}
			return hi[:n] + keyMidpoint(rest, hi[n:])
		}
	}
	l, h := 0, 26
	if lo != "" {
		l = strings.IndexByte(keyAlphabet, lo[0])
	}
	if hi != "" {
		h = strings.IndexByte(keyAlphabet, hi[0])
	}
	if h-l > 1 {
		return string(keyAlphabet[(l+h+1)/2])
	}
	if len(hi) > 1 {
		return hi[:1]
	}
	rest := ""
	if len(lo) > 1 {
		rest = lo[1:]
	}
	return string(keyAlphabet[l]) + keyMidpoint(rest, "")
}

// keyBetween: a key between prev and next (either may be ""), or false when they are invalid or out of order.
func keyBetween(prev, next string) (string, bool) {
	if prev != "" && !validKey(prev) || next != "" && !validKey(next) || next != "" && prev >= next {
		return "", false
	}
	return keyMidpoint(prev, next), true
}

// spreadKeys: n keys, evenly spaced, for re-keying a whole section.
func spreadKeys(n int) []string {
	digits, space := 2, 26*26
	for space <= (n+1)*2 {
		digits++
		space *= 26
	}
	step := float64(space) / float64(n+1)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		v := int(math.Floor(step*float64(i+1) + 0.5))
		if v%26 == 0 {
			v++
		}
		b := make([]byte, digits)
		for j := digits - 1; j >= 0; j-- {
			b[j] = keyAlphabet[v%26]
			v /= 26
		}
		out = append(out, string(b))
	}
	return out
}

type keyAssignment struct {
	ID  string
	Key string
}

// assignKeys: the keys to set after movedID was dropped into ordered (one section, new order).
// keys holds the current keys of all chats, also those outside the section, whose keys stay taken.
// One new key when both neighbours have keys (or are the list's end); else the whole section is
// re-keyed and only the changed keys are returned. T3's client does the same.
func assignKeys(ordered []string, keys map[string]string, movedID string) []keyAssignment {
	in := map[string]bool{}
	for _, id := range ordered {
		in[id] = true
	}
	taken := map[string]bool{}
	for id, k := range keys {
		if !in[id] && k != "" {
			taken[k] = true
		}
	}
	at := -1
	for i, id := range ordered {
		if id == movedID {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	prevOK, nextOK, prevKey, nextKey := true, true, "", ""
	if at > 0 {
		prevKey = keys[ordered[at-1]]
		prevOK = prevKey != ""
	}
	if at < len(ordered)-1 {
		nextKey = keys[ordered[at+1]]
		nextOK = nextKey != ""
	}
	if prevOK && nextOK {
		k, ok := keyBetween(prevKey, nextKey)
		for ok && taken[k] {
			k, ok = keyBetween(k, nextKey)
		}
		if ok {
			return []keyAssignment{{movedID, k}}
		}
	}
	var free []string
	for _, k := range spreadKeys(len(ordered) + len(taken)) {
		if !taken[k] {
			free = append(free, k)
		}
	}
	var out []keyAssignment
	for i, id := range ordered {
		if keys[id] != free[i] {
			out = append(out, keyAssignment{id, free[i]})
		}
	}
	return out
}
