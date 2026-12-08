// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build darwin || linux || freebsd

package detach

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Conn is one connection of the protocol.
type Conn struct {
	U     *net.UnixConn
	wmu   sync.Mutex
	buf   []byte
	files []*os.File
}

const maxMsg = 256 << 10

// NewConn wraps a connected socket.
func NewConn(u *net.UnixConn) *Conn { return &Conn{U: u} }

// FromFile makes a Conn of an inherited socket (the file stays the caller's to close), with the
// bytes a previous owner had read and not used.
func FromFile(f *os.File, pending []byte) (*Conn, error) {
	c, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	u, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, errors.New("not a Unix socket")
	}
	return &Conn{U: u, buf: append([]byte(nil), pending...)}, nil
}

// Pair is a connected pair: one end here, the other a file for a child process.
func Pair() (*Conn, *os.File, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	unix.CloseOnExec(fds[0])
	unix.CloseOnExec(fds[1])
	a := os.NewFile(uintptr(fds[0]), "doorway")
	defer a.Close()
	c, err := FromFile(a, nil)
	if err != nil {
		unix.Close(fds[1])
		return nil, nil, err
	}
	return c, os.NewFile(uintptr(fds[1]), "client"), nil
}

// Pending is what was read and not yet used.
func (c *Conn) Pending() []byte { return c.buf }

// Close closes the socket and any descriptors received and not taken.
func (c *Conn) Close() error {
	for _, f := range c.files {
		f.Close()
	}
	c.files = nil
	return c.U.Close()
}

// Send writes one message, with files passed along.
func (c *Conn) Send(m Msg, files ...*os.File) error {
	m.FDs = len(files)
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.U.SetWriteDeadline(time.Now().Add(3 * time.Second))
	var oob []byte
	if len(files) > 0 {
		fds := make([]int, len(files))
		for i, f := range files {
			// SyscallConn and not Fd: Fd would change the descriptor's blocking mode
			rc, err := f.SyscallConn()
			if err != nil {
				return err
			}
			if err := rc.Control(func(fd uintptr) { fds[i] = int(fd) }); err != nil {
				return err
			}
		}
		oob = unix.UnixRights(fds...)
	}
	for len(b) > 0 {
		n, _, err := c.U.WriteMsgUnix(b, oob, nil)
		if err != nil {
			return err
		}
		b, oob = b[n:], nil
	}
	return nil
}

// Recv reads one message and the files that came with it. The read deadline is the caller's; a
// partly read message is kept for the next call.
func (c *Conn) Recv() (Msg, []*os.File, error) {
	for {
		if i := bytes.IndexByte(c.buf, '\n'); i >= 0 {
			var m Msg
			err := json.Unmarshal(c.buf[:i], &m)
			c.buf = c.buf[i+1:]
			if err != nil {
				return Msg{}, nil, err
			}
			var files []*os.File
			if n := min(m.FDs, len(c.files)); n > 0 {
				files, c.files = c.files[:n:n], c.files[n:]
			}
			return m, files, nil
		}
		if len(c.buf) > maxMsg {
			return Msg{}, nil, errors.New("message too long")
		}
		p := make([]byte, 4096)
		oob := make([]byte, unix.CmsgSpace(4*4))
		n, oobn, _, _, err := c.U.ReadMsgUnix(p, oob)
		if oobn > 0 {
			c.take(oob[:oobn])
		}
		if n > 0 {
			c.buf = append(c.buf, p[:n]...)
		}
		if err != nil {
			return Msg{}, nil, err
		}
		if n == 0 {
			return Msg{}, nil, io.EOF
		}
	}
}

func (c *Conn) take(oob []byte) {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return
	}
	for _, m := range msgs {
		fds, err := unix.ParseUnixRights(&m)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			unix.CloseOnExec(fd)
			c.files = append(c.files, os.NewFile(uintptr(fd), "passed"))
		}
	}
}

// Peer is the user and process at the other end. pid is 0 where the system does not say.
func (c *Conn) Peer() (uid, pid int, err error) {
	rc, err := c.U.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	cerr := rc.Control(func(fd uintptr) { uid, pid, err = peerCred(int(fd)) })
	if cerr != nil {
		return 0, 0, cerr
	}
	return uid, pid, err
}
