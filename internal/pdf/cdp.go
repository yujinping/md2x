package pdf

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// errClosed reports that the browser pipe closed before a reply arrived.
var errClosed = errors.New("browser connection closed")

type cdpMessage struct {
	ID        int             `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpError       `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

// cdpConn speaks the DevTools protocol over the browser's debugging pipe:
// newline-free JSON documents separated by NUL bytes, one per direction.
type cdpConn struct {
	out io.WriteCloser

	writeMu sync.Mutex
	seq     int

	mu      sync.Mutex
	pending map[int]chan cdpMessage
	closed  bool
	readErr error
}

func newCDP(in io.Reader, out io.WriteCloser) *cdpConn {
	c := &cdpConn{out: out, pending: map[int]chan cdpMessage{}}
	go c.readLoop(in)
	return c
}

func (c *cdpConn) readLoop(in io.Reader) {
	reader := bufio.NewReaderSize(in, 1<<20)
	for {
		chunk, err := reader.ReadBytes(0)
		if len(chunk) > 1 {
			var m cdpMessage
			if jsonErr := json.Unmarshal(chunk[:len(chunk)-1], &m); jsonErr == nil && m.ID != 0 {
				c.mu.Lock()
				waiter := c.pending[m.ID]
				delete(c.pending, m.ID)
				c.mu.Unlock()
				if waiter != nil {
					waiter <- m
				}
			}
		}
		if err != nil {
			c.mu.Lock()
			c.closed = true
			if c.readErr == nil {
				c.readErr = err
			}
			waiters := c.pending
			c.pending = map[int]chan cdpMessage{}
			c.mu.Unlock()
			for _, waiter := range waiters {
				close(waiter)
			}
			return
		}
	}
}

// call sends one command and waits for its reply. sessionID is empty for
// browser-level commands.
func (c *cdpConn) call(ctx context.Context, sessionID, method string, params, result any) error {
	c.writeMu.Lock()
	c.seq++
	id := c.seq
	c.writeMu.Unlock()

	payload, err := json.Marshal(cdpMessage{ID: id, Method: method, Params: marshalParams(params), SessionID: sessionID})
	if err != nil {
		return err
	}
	waiter := make(chan cdpMessage, 1)
	c.mu.Lock()
	if c.closed {
		err := c.readErr
		c.mu.Unlock()
		if err == nil {
			err = errClosed
		}
		return fmt.Errorf("%s: %w", method, err)
	}
	c.pending[id] = waiter
	c.mu.Unlock()

	c.writeMu.Lock()
	_, writeErr := c.out.Write(append(payload, 0))
	c.writeMu.Unlock()
	if writeErr != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("%s: write: %w", method, writeErr)
	}

	select {
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("%s: %w", method, ctx.Err())
	case reply, ok := <-waiter:
		if !ok {
			c.mu.Lock()
			err := c.readErr
			c.mu.Unlock()
			if err == nil {
				err = errClosed
			}
			return fmt.Errorf("%s: %w", method, err)
		}
		if reply.Error != nil {
			detail := reply.Error.Message
			if reply.Error.Data != "" {
				detail += ": " + reply.Error.Data
			}
			return fmt.Errorf("%s: %s", method, detail)
		}
		if result == nil || len(reply.Result) == 0 {
			return nil
		}
		return json.Unmarshal(reply.Result, result)
	}
}

func marshalParams(params any) json.RawMessage {
	if params == nil {
		return nil
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil
	}
	return encoded
}
