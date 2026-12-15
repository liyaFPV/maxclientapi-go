package maxclientapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestQRLoginProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.Close()
		for _, opcode := range []int{6, 288, 289, 291} {
			var req struct {
				Opcode, Seq int
				Payload     map[string]interface{}
			}
			packet, err := readPacket(ws)
			if err != nil {
				t.Error(err)
				return
			}
			encoded, err := json.Marshal(packet)
			if err != nil {
				t.Error(err)
				return
			}
			if err := json.Unmarshal(encoded, &req); err != nil {
				t.Error(err)
				return
			}
			if req.Opcode != opcode {
				t.Errorf("opcode %d, want %d", req.Opcode, opcode)
				return
			}
			var payload interface{} = map[string]interface{}{}
			switch opcode {
			case 6:
				if req.Payload["deviceId"] != "device" {
					t.Error("missing device")
				}
			case 288:
				payload = map[string]interface{}{"qrLink": "https://example.com/qr", "trackId": "track", "expiresAt": time.Now().Add(time.Minute).UnixMilli(), "pollingInterval": 1000}
			case 289:
				payload = map[string]interface{}{"status": map[string]interface{}{"loginAvailable": true}}
			case 291:
				payload = map[string]interface{}{"tokenAttrs": map[string]interface{}{"LOGIN": map[string]string{"token": "secret"}}}
			}
			response, err := encodePacket(1, req.Seq, opcode, payload)
			if err != nil {
				t.Error(err)
				return
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, response); err != nil {
				t.Error(err)
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := runQRLogin(ctx, "device", &loginPage{}, "ws"+strings.TrimPrefix(server.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Token != "secret" || s.DeviceID != "device" {
		t.Fatal("incorrect session")
	}
}

func TestLoginPage(t *testing.T) {
	p := &loginPage{status: "Ready", png: []byte("png")}
	h := p.handler("/login/secret")
	for _, tc := range []struct {
		path string
		code int
	}{{"/", 404}, {"/login/wrong", 404}, {"/login/secret", 200}, {"/login/secret/qr.png", 200}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.code {
			t.Errorf("%s: %d", tc.path, w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Error("missing cache protection")
		}
	}
}
