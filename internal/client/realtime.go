package client

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// RealtimeListener maintains a reconnecting WebSocket connection to
// `/v1/realtime` using Go's standard library (zero external dependencies).
type RealtimeListener struct {
	wsURL string
	token string

	Events    chan RealtimeEvent
	Connected chan bool
}

// NewRealtimeListener creates a listener for the given ws:// or wss:// URL.
func NewRealtimeListener(wsURL, sessionToken string) *RealtimeListener {
	return &RealtimeListener{
		wsURL:     wsURL,
		token:     strings.TrimSpace(sessionToken),
		Events:    make(chan RealtimeEvent, 32),
		Connected: make(chan bool, 8),
	}
}

// Start runs the reconnect loop until ctx is canceled.
func (l *RealtimeListener) Start(ctx context.Context) {
	if l.wsURL == "" || l.token == "" {
		return
	}
	backoff := 2 * time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			l.emitConnected(false)
			return
		}
		err := l.connectAndRead(ctx)
		l.emitConnected(false)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		} else {
			backoff = 2 * time.Second
		}
	}
}

func (l *RealtimeListener) emitConnected(ok bool) {
	select {
	case l.Connected <- ok:
	default:
	}
}

func (l *RealtimeListener) emitEvent(evt RealtimeEvent) {
	select {
	case l.Events <- evt:
	default:
	}
}

func (l *RealtimeListener) connectAndRead(ctx context.Context) error {
	u, err := url.Parse(l.wsURL)
	if err != nil {
		return err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		if strings.EqualFold(u.Scheme, "wss") {
			host += ":443"
		} else {
			host += ":80"
		}
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if strings.EqualFold(u.Scheme, "wss") {
		conn, err = tls.DialWithDialer(dialer, "tcp", host, &tls.Config{
			ServerName: u.Hostname(),
			MinVersion: tls.VersionTLS12,
		})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return err
	}
	defer conn.Close()

	// Cancel blocking reads when context ends.
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stopWatch:
		}
	}()

	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return err
	}
	wsKey := base64.StdEncoding.EncodeToString(keyBytes)

	reqURI := u.RequestURI()
	if reqURI == "" {
		reqURI = "/"
	}
	reqStr := fmt.Sprintf(
		"GET %s HTTP/1.1\r\n"+
			"Host: %s\r\n"+
			"Upgrade: websocket\r\n"+
			"Connection: Upgrade\r\n"+
			"Sec-WebSocket-Key: %s\r\n"+
			"Sec-WebSocket-Version: 13\r\n"+
			"Authorization: Bearer %s\r\n\r\n",
		reqURI, u.Host, wsKey, l.token,
	)
	if _, err := io.WriteString(conn, reqStr); err != nil {
		return err
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return fmt.Errorf("websocket upgrade failed: %s", resp.Status)
	}
	expectedAccept := computeAcceptKey(wsKey)
	if resp.Header.Get("Sec-WebSocket-Accept") != expectedAccept {
		return errors.New("websocket upgrade failed: invalid Sec-WebSocket-Accept")
	}

	l.emitConnected(true)

	for {
		opcode, payload, err := readWSFrame(br)
		if err != nil {
			return err
		}
		switch opcode {
		case 0x1: // text frame
			var evt RealtimeEvent
			if err := json.Unmarshal(payload, &evt); err == nil && evt.Type != "" {
				l.emitEvent(evt)
			}
		case 0x9: // ping -> pong
			_ = writeMaskedWSFrame(conn, 0xA, payload)
		case 0x8: // close
			return io.EOF
		}
	}
}

func computeAcceptKey(key string) string {
	h := sha1.New()
	_, _ = io.WriteString(h, key)
	_, _ = io.WriteString(h, wsGUID)
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}
	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	length := int64(hdr[1] & 0x7F)

	switch length {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext))
	}

	const maxFrameSize = 1 << 20 // 1 MiB safety cap
	if length < 0 || length > maxFrameSize {
		return 0, nil, fmt.Errorf("websocket frame too large: %d", length)
	}

	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(r, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return opcode, payload, nil
}

func writeMaskedWSFrame(w io.Writer, opcode byte, payload []byte) error {
	var maskKey [4]byte
	if _, err := rand.Read(maskKey[:]); err != nil {
		return err
	}
	header := make([]byte, 0, 14)
	header = append(header, 0x80|(opcode&0x0F))

	n := len(payload)
	switch {
	case n < 126:
		header = append(header, 0x80|byte(n))
	case n <= 65535:
		header = append(header, 0x80|126, byte(n>>8), byte(n))
	default:
		header = append(header, 0x80|127)
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		header = append(header, ext[:]...)
	}
	header = append(header, maskKey[:]...)

	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ maskKey[i%4]
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	if n > 0 {
		_, err := w.Write(masked)
		return err
	}
	return nil
}
