package maxclientapi

import (
	"fmt"
	"testing"
)

func TestSessionCapture(t *testing.T) {
	for _, tc := range []struct {
		name     string
		address  string
		response string
		want     bool
	}{
		{"current endpoint", DefaultWebSocketURL, `{"opcode":19,"cmd":1,"seq":2,"payload":{}}`, true},
		{"success", "wss://ws-api.oneme.ru/websocket", `{"opcode":19,"cmd":1,"seq":2,"payload":{}}`, true},
		{"wrong sequence", "wss://ws-api.oneme.ru/websocket", `{"opcode":19,"cmd":1,"seq":3,"payload":{}}`, false},
		{"server error", "wss://ws-api.oneme.ru/websocket", `{"opcode":19,"cmd":3,"seq":2,"payload":{}}`, false},
		{"payload error", "wss://ws-api.oneme.ru/websocket", `{"opcode":19,"cmd":1,"seq":2,"payload":{"error":"expired"}}`, false},
		{"untrusted host", "wss://evil.example/websocket", `{"opcode":19,"cmd":1,"seq":2,"payload":{}}`, false},
		{"invalid JSON", "wss://ws-api.oneme.ru/websocket", `broken`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSessionCapture()
			c.created("ws", tc.address)
			c.sent("ws", `{"opcode":6,"cmd":0,"seq":1,"payload":{"deviceId":"device"}}`)
			c.sent("ws", `{"opcode":19,"cmd":0,"seq":2,"payload":{"token":"secret"}}`)
			s := c.received("ws", tc.response)
			if (s != nil) != tc.want {
				t.Fatalf("captured = %v, want %v", s != nil, tc.want)
			}
			if s != nil && (s.Token != "secret" || s.DeviceID != "device") {
				t.Fatal("incorrect session")
			}
		})
	}
}

func TestCaptureDoesNotMixConnections(t *testing.T) {
	c := newSessionCapture()
	for i := 0; i < 2; i++ {
		c.created(fmt.Sprint(i), "wss://ws-api.oneme.ru/websocket")
	}
	c.sent("0", `{"opcode":6,"payload":{"deviceId":"device"}}`)
	c.sent("1", `{"opcode":19,"seq":2,"payload":{"token":"secret"}}`)
	if c.received("1", `{"opcode":19,"cmd":1,"seq":2,"payload":{}}`) != nil {
		t.Fatal("mixed credentials from different connections")
	}
	c.closed("0")
	if len(c.connections) != 1 {
		t.Fatal("closed connection retained")
	}
}
