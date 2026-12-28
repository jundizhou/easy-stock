// Package tdx reads Shanghai and Shenzhen quotes using the TongdaXin MAC protocol.
package tdx

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
)

type Client struct {
	hosts      []string
	slots      chan struct{}
	mu         sync.Mutex
	next       int
	failures   []int
	retryAfter []time.Time
}

func NewClient() *Client {
	hosts := gotdx.MACHostAddresses()
	return &Client{
		hosts:      hosts,
		slots:      make(chan struct{}, 6),
		failures:   make([]int, len(hosts)),
		retryAfter: make([]time.Time, len(hosts)),
	}
}

// The SDK's message constructors share a sequence counter. Serialize construction
// only. Each exchange owns its socket and observes the caller's cancellation.
var messageMu sync.Mutex

// pickHost round-robins across healthy hosts so concurrent requests spread
// evenly across all MAC endpoints instead of bursting a single IP. If every
// untried host is temporarily cooling down, it still selects the one with the
// earliest retryAfter as a recovery probe so a brief hiccup never causes a
// 30-second total blackout.
func (c *Client) pickHost(tried []bool) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.hosts) == 0 {
		return 0, false
	}
	now := time.Now()
	for offset := range c.hosts {
		i := (c.next + offset) % len(c.hosts)
		if tried[i] {
			continue
		}
		if !now.Before(c.retryAfter[i]) {
			c.next = (i + 1) % len(c.hosts)
			return i, true
		}
	}
	// Fallback probe: choose the untried host closest to exiting cooldown.
	best := -1
	for i := range c.hosts {
		if tried[i] {
			continue
		}
		if best < 0 || c.retryAfter[i].Before(c.retryAfter[best]) {
			best = i
		}
	}
	if best >= 0 {
		c.next = (best + 1) % len(c.hosts)
		return best, true
	}
	return 0, false
}

type message interface {
	proto.RequestBuilder
	proto.ResponseParser
}

func (c *Client) request(parent context.Context, method uint16, msg message) error {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-parent.Done():
		return parent.Err()
	}
	body, err := msg.BuildRequest()
	if err != nil {
		return err
	}

	maxAttempts := min(3, max(1, len(c.hosts)))
	tried := make([]bool, len(c.hosts))
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if parent.Err() != nil {
			return parent.Err()
		}
		i, ok := c.pickHost(tried)
		if !ok {
			if lastErr != nil {
				return lastErr
			}
			return errors.New("通达信行情连接暂不可用")
		}
		tried[i] = true
		ctx, cancel := context.WithTimeout(parent, 3500*time.Millisecond)
		header, payload, reqErr := exchange(ctx, c.hosts[i], body, method)
		cancel()
		if parent.Err() != nil {
			return parent.Err()
		}
		if reqErr != nil {
			c.mu.Lock()
			if i < len(c.failures) {
				c.failures[i]++
				backoff := min(time.Duration(c.failures[i])*5*time.Second, 15*time.Second)
				c.retryAfter[i] = time.Now().Add(backoff)
			}
			c.mu.Unlock()
			lastErr = fmt.Errorf("通达信行情请求失败: %w", reqErr)
			continue
		}
		c.mu.Lock()
		if i < len(c.failures) {
			c.failures[i] = 0
			c.retryAfter[i] = time.Time{}
		}
		c.mu.Unlock()
		return msg.ParseResponse(&header, payload)
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("通达信行情连接暂不可用")
}

func exchange(ctx context.Context, host string, request []byte, method uint16) (proto.RespHeader, []byte, error) {
	var header proto.RespHeader
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", host)
	if err != nil {
		return header, nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return header, nil, err
		}
	}
	if _, err := conn.Write(request); err != nil {
		return header, nil, err
	}
	if err := binary.Read(conn, binary.LittleEndian, &header); err != nil {
		return header, nil, err
	}
	if header.Method != method || header.ZipSize == 0 || header.UnZipSize == 0 {
		return header, nil, errors.New("通达信返回无效行情帧")
	}
	payload := make([]byte, int(header.ZipSize))
	if _, err := io.ReadFull(conn, payload); err != nil {
		return header, nil, err
	}
	if header.ZipSize != header.UnZipSize {
		r, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return header, nil, err
		}
		defer r.Close()
		payload, err = io.ReadAll(io.LimitReader(r, int64(header.UnZipSize)+1))
		if err != nil {
			return header, nil, err
		}
		if len(payload) != int(header.UnZipSize) {
			return header, nil, errors.New("通达信行情长度不符")
		}
	}
	return header, payload, nil
}
