// SPDX-License-Identifier: Apache-2.0

// Package mqtt is a dependency-free MQTT 3.1.1 client covering just what the
// host runtime needs to bridge a WiFi DAQ: connect to a broker, subscribe to a
// telemetry topic, publish commands, and keep the connection alive. It is
// deliberately minimal (QoS 0), pure Go, and works inside the distroless image
// with no external module.
package mqtt

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

const (
	pktCONNECT    = 1
	pktCONNACK    = 2
	pktPUBLISH    = 3
	pktSUBSCRIBE  = 8
	pktSUBACK     = 9
	pktPINGREQ    = 12
	pktPINGRESP   = 13
	pktDISCONNECT = 14

	// maxPacketBytes caps an incoming packet's remaining length to bound the
	// per-packet allocation (telemetry/command lines are tens of bytes).
	maxPacketBytes = 1 << 16 // 64 KiB
)

// Options configures a Dial.
type Options struct {
	ClientID    string
	Keepalive   time.Duration
	Username    string // optional MQTT auth; empty = anonymous
	Password    string
	WillTopic   string
	WillPayload []byte
	WillRetain  bool
}

// Client is a minimal MQTT 3.1.1 client. It is safe for one Run loop plus
// concurrent Publish/Subscribe calls (writes are mutex-serialized).
type Client struct {
	conn      net.Conn
	rd        *bufio.Reader
	wmu       sync.Mutex // serializes writes
	keepalive time.Duration
	idmu      sync.Mutex
	nextID    uint16
}

// Dial opens a TCP connection to addr ("host:port"), performs the MQTT CONNECT
// handshake, and returns a connected client or an error.
func Dial(ctx context.Context, addr string, opts Options) (*Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, rd: bufio.NewReader(conn), keepalive: opts.Keepalive, nextID: 1}
	if c.keepalive <= 0 {
		c.keepalive = 30 * time.Second
	}
	if err := c.sendConnect(opts); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	header, payload, err := c.readRaw()
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if header>>4 != pktCONNACK || len(payload) < 2 || payload[1] != 0 {
		_ = conn.Close()
		return nil, fmt.Errorf("mqtt: connection refused (connack %v)", payload)
	}
	return c, nil
}

func (c *Client) sendConnect(opts Options) error {
	var p []byte
	p = append(p, 0, 4, 'M', 'Q', 'T', 'T') // protocol name
	p = append(p, 4)                        // protocol level 3.1.1
	flags := byte(0x02)                     // clean session
	if opts.WillTopic != "" {
		flags |= 0x04
		if opts.WillRetain {
			flags |= 0x20
		}
	}
	if opts.Username != "" {
		flags |= 0x80
		if opts.Password != "" {
			flags |= 0x40
		}
	}
	p = append(p, flags)
	ka := uint16(c.keepalive / time.Second)
	if ka == 0 {
		ka = 30
	}
	p = append(p, byte(ka>>8), byte(ka))
	p = appendString(p, opts.ClientID)
	if opts.WillTopic != "" {
		p = appendString(p, opts.WillTopic)
		p = appendBytesField(p, opts.WillPayload)
	}
	// Username/password fields follow the will, per MQTT 3.1.1 order.
	if opts.Username != "" {
		p = appendString(p, opts.Username)
		if opts.Password != "" {
			p = appendString(p, opts.Password)
		}
	}
	return c.writePacket(pktCONNECT<<4, p)
}

// Subscribe requests a subscription to topic at the given QoS. The SUBACK is
// consumed (and ignored) by the Run loop.
func (c *Client) Subscribe(topic string, qos byte) error {
	c.idmu.Lock()
	id := c.nextID
	c.nextID++
	c.idmu.Unlock()
	var p []byte
	p = append(p, byte(id>>8), byte(id))
	p = appendString(p, topic)
	p = append(p, qos)
	return c.writePacket(pktSUBSCRIBE<<4|0x02, p) // SUBSCRIBE mandates flag bit 1
}

// Publish sends a QoS 0 PUBLISH to topic.
func (c *Client) Publish(topic string, payload []byte) error {
	var p []byte
	p = appendString(p, topic)
	p = append(p, payload...)
	return c.writePacket(pktPUBLISH<<4, p)
}

// Run reads incoming packets until ctx is cancelled or the connection drops,
// invoking onMessage for each PUBLISH. It also drives keepalive PINGREQs. It
// returns the terminating error (nil on a clean ctx cancel).
func (c *Client) Run(ctx context.Context, onMessage func(topic string, payload []byte)) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(c.keepalive / 2)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				_ = c.writePacket(pktPINGREQ<<4, nil)
			}
		}
	}()
	go func() {
		<-ctx.Done()
		_ = c.conn.Close()
	}()
	for {
		header, payload, err := c.readRaw()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if header>>4 == pktPUBLISH {
			if topic, msg, ok := parsePublish(header, payload); ok && onMessage != nil {
				onMessage(topic, msg)
			}
		}
		// PINGRESP / SUBACK / CONNACK need no handling at QoS 0.
	}
}

// Close sends DISCONNECT and closes the connection.
func (c *Client) Close() error {
	_ = c.writePacket(pktDISCONNECT<<4, nil)
	return c.conn.Close()
}

func (c *Client) writePacket(header byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	buf := make([]byte, 0, 5+len(payload))
	buf = append(buf, header)
	buf = append(buf, encodeRemLen(len(payload))...)
	buf = append(buf, payload...)
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(buf)
	return err
}

func (c *Client) readRaw() (byte, []byte, error) {
	header, err := c.rd.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	remLen, err := readRemLen(c.rd)
	if err != nil {
		return 0, nil, err
	}
	// Guard against a hostile/compromised broker claiming a huge packet: MQTT
	// allows up to ~256 MB remaining length, but our telemetry/command payloads
	// are tens of bytes. Cap the allocation to a generous bound.
	if remLen > maxPacketBytes {
		return 0, nil, fmt.Errorf("mqtt: packet too large (%d bytes)", remLen)
	}
	payload := make([]byte, remLen)
	if remLen > 0 {
		if _, err := io.ReadFull(c.rd, payload); err != nil {
			return 0, nil, err
		}
	}
	return header, payload, nil
}

func appendString(b []byte, s string) []byte {
	b = append(b, byte(len(s)>>8), byte(len(s)))
	return append(b, s...)
}

func appendBytesField(b, p []byte) []byte {
	b = append(b, byte(len(p)>>8), byte(len(p)))
	return append(b, p...)
}

func encodeRemLen(n int) []byte {
	if n == 0 {
		return []byte{0}
	}
	var out []byte
	for n > 0 {
		digit := byte(n % 128)
		n /= 128
		if n > 0 {
			digit |= 0x80
		}
		out = append(out, digit)
	}
	return out
}

func readRemLen(r *bufio.Reader) (int, error) {
	value, mult := 0, 1
	for i := 0; i < 4; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value += int(b&0x7f) * mult
		if b&0x80 == 0 {
			return value, nil
		}
		mult *= 128
	}
	return 0, errors.New("mqtt: malformed remaining length")
}

// parsePublish extracts the topic and message from a PUBLISH payload, honoring
// the QoS bits in the fixed header (a QoS>0 message carries a 2-byte packet id
// after the topic).
func parsePublish(header byte, p []byte) (string, []byte, bool) {
	if len(p) < 2 {
		return "", nil, false
	}
	tlen := int(p[0])<<8 | int(p[1])
	if len(p) < 2+tlen {
		return "", nil, false
	}
	topic := string(p[2 : 2+tlen])
	rest := p[2+tlen:]
	if qos := (header >> 1) & 0x03; qos > 0 {
		if len(rest) < 2 {
			return "", nil, false
		}
		rest = rest[2:]
	}
	return topic, rest, true
}
