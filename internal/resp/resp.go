// Package resp is a minimal RESP2 client shared by the Valkey-backed stores.
package resp

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Conn is one connection; calls are serialized.
type Conn struct {
	mu   sync.Mutex
	addr string
	pass string
	c    net.Conn
	r    *bufio.Reader
}

type Err string

func (e Err) Error() string { return string(e) }

func (c *Conn) connect() error {
	nc, err := net.DialTimeout("tcp", c.addr, 2*time.Second)
	if err != nil {
		return err
	}
	c.c, c.r = nc, bufio.NewReader(nc)
	if c.pass != "" {
		if _, err := c.roundtrip("AUTH", c.pass); err != nil {
			nc.Close()
			c.c = nil
			return err
		}
	}
	return nil
}

// Do sends commands as one pipeline and returns each reply (string, []byte, int64, []any, nil).
func (c *Conn) Do(cmds ...[]string) ([]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.c == nil {
		if err := c.connect(); err != nil {
			return nil, err
		}
	}
	out, err := c.pipeline(cmds)
	if err != nil {
		if _, isResp := err.(Err); !isResp { // network error: drop the connection, next call redials
			c.c.Close()
			c.c = nil
		}
	}
	return out, err
}

func (c *Conn) roundtrip(args ...string) (any, error) {
	out, err := c.pipeline([][]string{args})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func (c *Conn) pipeline(cmds [][]string) ([]any, error) {
	c.c.SetDeadline(time.Now().Add(5 * time.Second))
	var b strings.Builder
	for _, a := range cmds {
		fmt.Fprintf(&b, "*%d\r\n", len(a))
		for _, s := range a {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(s), s)
		}
	}
	if _, err := io.WriteString(c.c, b.String()); err != nil {
		return nil, err
	}
	out := make([]any, len(cmds))
	var first error
	for i := range cmds {
		v, err := c.read()
		if e, ok := err.(Err); ok {
			if first == nil {
				first = e
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, first
}

func (c *Conn) read() (any, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if line == "" {
		return nil, fmt.Errorf("empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, Err(line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return nil, err
		}
		return buf[:n], nil
	case '*':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return nil, nil
		}
		arr := make([]any, n)
		for i := range arr {
			if arr[i], err = c.read(); err != nil {
				if _, ok := err.(Err); !ok {
					return nil, err
				}
			}
		}
		return arr, nil
	}
	return nil, fmt.Errorf("unexpected reply %q", line)
}

// New returns a client for addr; password may be empty. It dials on first use.
func New(addr, password string) *Conn { return &Conn{addr: addr, pass: password} }
