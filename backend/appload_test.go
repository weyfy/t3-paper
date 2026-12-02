package main

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A fake AppLoad end: listens like management.cpp, sends header+body (an empty body as an empty packet).
func TestAppLoadFraming(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	lfd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(lfd)
	if err := syscall.Bind(lfd, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(lfd, 1); err != nil {
		t.Fatal(err)
	}
	c, err := dialAppLoad(path)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(c.fd)
	afd, _, err := syscall.Accept(lfd)
	if err != nil {
		t.Fatal(err)
	}
	put := func(typ uint32, body string) {
		var h [8]byte
		binary.LittleEndian.PutUint32(h[0:], typ)
		binary.LittleEndian.PutUint32(h[4:], uint32(len(body)))
		syscall.Write(afd, h[:])
		syscall.Write(afd, []byte(body))
	}
	put(3, `{"id":"x"}`)
	put(4, "")
	put(5, "äö")
	buf := make([]byte, maxPacket)
	for _, want := range []struct {
		typ  uint32
		body string
	}{{3, `{"id":"x"}`}, {4, ""}, {5, "äö"}} {
		typ, body, err := c.recv(buf)
		if err != nil || typ != want.typ || body != want.body {
			t.Fatalf("got %d %q %v, want %d %q", typ, body, err, want.typ, want.body)
		}
	}
	if err := c.send(101, `{"a":1}`); err != nil {
		t.Fatal(err)
	}
	var h [8]byte
	syscall.Read(afd, h[:])
	n := binary.LittleEndian.Uint32(h[4:])
	b := make([]byte, 64)
	got, _ := syscall.Read(afd, b)
	if binary.LittleEndian.Uint32(h[:4]) != 101 || int(n) != got || string(b[:got]) != `{"a":1}` {
		t.Fatalf("send framing: %v %q", h, b[:got])
	}
	syscall.Close(afd)
	if _, _, err := c.recv(buf); err == nil {
		t.Fatal("closed socket must end recv")
	}
}

func TestAppLoadEmptyAndLimits(t *testing.T) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	c := &conn{fd: pair[0]}
	if err := c.send(9, ""); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 8)
	if n, err := syscall.Read(pair[1], b); err != nil || n != 8 || binary.LittleEndian.Uint32(b[4:]) != 2 {
		t.Fatalf("header %v %d %v", b, n, err)
	}
	if n, err := syscall.Read(pair[1], b); err != nil || string(b[:n]) != "{}" {
		t.Fatalf("body %q %v", b[:n], err)
	}
	closed := &conn{fd: -1}
	if err := closed.send(1, strings.Repeat("x", 10<<20)); err != syscall.EBADF {
		t.Fatalf("limit must reach socket: %v", err)
	}
	if err := closed.send(1, strings.Repeat("x", (10<<20)+1)); err == nil || err.Error() != "message too large" {
		t.Fatalf("over limit: %v", err)
	}
	var h [8]byte
	binary.LittleEndian.PutUint32(h[4:], 9)
	if _, err := syscall.Write(pair[1], h[:]); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.recv(make([]byte, 8)); err == nil || err.Error() != "message too large" {
		t.Fatalf("short buffer: %v", err)
	}
}
