package main

// AppLoad backend protocol (asivery/rm-appload, src/management.cpp): AppLoad starts the backend with
// argv[1] = a unix SOCK_SEQPACKET socket path. Each message is a header packet {type int32, length int32}
// in host byte order, then a body packet of `length` bytes. AppLoad always sends the body packet, even an
// empty one, but reads a body only when length > 0, so we never send an empty body.
// Raw syscalls, not net.Conn: Go treats a zero-length seqpacket read as EOF.

import (
	"encoding/binary"
	"errors"
	"sync"
	"syscall"
)

const (
	maxPacket          = 10 << 20
	msgSystemTerminate = 0xFFFFFFFF
)

type conn struct {
	fd int
	mu sync.Mutex
}

func dialAppLoad(path string) (*conn, error) {
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := syscall.Connect(fd, &syscall.SockaddrUnix{Name: path}); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return &conn{fd: fd}, nil
}

func (c *conn) send(typ uint32, body string) error {
	if body == "" {
		body = "{}"
	}
	if len(body) > maxPacket {
		return errors.New("message too large")
	}
	var h [8]byte
	binary.LittleEndian.PutUint32(h[0:], typ)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(body)))
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := syscall.Write(c.fd, h[:]); err != nil {
		return err
	}
	_, err := syscall.Write(c.fd, []byte(body))
	return err
}

func (c *conn) read(buf []byte) (int, error) {
	for {
		n, err := syscall.Read(c.fd, buf)
		if err == syscall.EINTR {
			continue
		}
		return n, err
	}
}

// recv returns the next message; an error means the frontend is gone.
func (c *conn) recv(buf []byte) (uint32, string, error) {
	var h [8]byte
	n, err := c.read(h[:])
	if err != nil {
		return 0, "", err
	}
	if n == 0 {
		return 0, "", errors.New("socket closed")
	}
	if n != 8 {
		return 0, "", errors.New("short header")
	}
	typ := binary.LittleEndian.Uint32(h[0:])
	size := binary.LittleEndian.Uint32(h[4:])
	if size > maxPacket || int(size) > len(buf) {
		return 0, "", errors.New("message too large")
	}
	got, err := c.read(buf[:max(int(size), 1)])
	if err != nil {
		return 0, "", err
	}
	return typ, string(buf[:min(got, int(size))]), nil
}
