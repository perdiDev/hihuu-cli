package client

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRealtimeListener_ReceivesEventsAndHandlesPing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/realtime" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		key := r.Header.Get("Sec-WebSocket-Key")
		accept := computeAcceptKey(key)

		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijack unsupported", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()

		_, _ = rw.WriteString(
			"HTTP/1.1 101 Switching Protocols\r\n" +
				"Upgrade: websocket\r\n" +
				"Connection: Upgrade\r\n" +
				"Sec-WebSocket-Accept: " + accept + "\r\n\r\n",
		)
		_ = rw.Flush()

		// Send a ping frame followed by a JSON text event frame.
		writeServerFrame(conn, 0x9, []byte("hi"))
		br := bufio.NewReader(conn)
		opcode, pong, err := readWSFrame(br)
		if err != nil || opcode != 0xA || string(pong) != "hi" {
			return
		}

		evtBytes, _ := json.Marshal(RealtimeEvent{
			Type:    "tasks.updated",
			Version: 1,
			TS:      1767000000,
			Data:    json.RawMessage(`{"action":"created"}`),
		})
		writeServerFrame(conn, 0x1, evtBytes)
		time.Sleep(150 * time.Millisecond)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/realtime"
	listener := NewRealtimeListener(wsURL, "test-token")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go listener.Start(ctx)

	select {
	case ok := <-listener.Connected:
		if !ok {
			t.Fatalf("expected connected=true")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for connect")
	}

	select {
	case evt := <-listener.Events:
		if evt.Type != "tasks.updated" {
			t.Fatalf("got event type %q, want tasks.updated", evt.Type)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for realtime event")
	}
}

func writeServerFrame(conn net.Conn, opcode byte, payload []byte) {
	hdr := []byte{0x80 | opcode, byte(len(payload))}
	_, _ = conn.Write(hdr)
	if len(payload) > 0 {
		_, _ = conn.Write(payload)
	}
}
