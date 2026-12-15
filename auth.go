package maxclientapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// BrowserLoginOptions настраивает интерактивный вход на официальном сайте MAX.
type BrowserLoginOptions struct {
	// BrowserPath — путь к Chrome/Chromium; пустая строка включает автоопределение.
	BrowserPath string
	// Timeout ограничивает ожидание входа; по умолчанию 5 минут.
	Timeout time.Duration
}

// LoginWithBrowser открывает отдельное окно браузера с временным профилем.
// Войдите обычным способом на web.max.ru (например, подтвердите QR-код).
// Сессия возвращается только после успешного ответа на авторизацию WebSocket.
// Браузер и временный профиль удаляются после завершения. Нужна графическая среда.
func LoginWithBrowser(ctx context.Context, options BrowserLoginOptions) (*Session, error) {
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.Flag("headless", false))
	if options.BrowserPath != "" {
		opts = append(opts, chromedp.ExecPath(options.BrowserPath))
	}
	allocator, closeAllocator := chromedp.NewExecAllocator(ctx, opts...)
	defer closeAllocator()
	browser, closeBrowser := chromedp.NewContext(allocator)
	defer closeBrowser()

	result := make(chan Session, 1)
	capture := newSessionCapture()
	chromedp.ListenTarget(browser, func(event interface{}) {
		var session *Session
		switch e := event.(type) {
		case *network.EventWebSocketCreated:
			capture.created(string(e.RequestID), e.URL)
		case *network.EventWebSocketFrameSent:
			capture.sent(string(e.RequestID), browserFrameData(e.Response))
		case *network.EventWebSocketFrameReceived:
			session = capture.received(string(e.RequestID), browserFrameData(e.Response))
		case *network.EventWebSocketClosed:
			capture.closed(string(e.RequestID))
		}
		if session != nil {
			select {
			case result <- *session:
			default:
			}
		}
	})
	if err := chromedp.Run(browser, network.Enable(), chromedp.Navigate("https://web.max.ru")); err != nil {
		return nil, fmt.Errorf("open MAX login (Chrome/Chromium and a graphical display are required): %w", err)
	}
	select {
	case s := <-result:
		return &s, nil
	case <-browser.Done():
		return nil, fmt.Errorf("MAX browser login interrupted: %w", browser.Err())
	}
}

func browserFrameData(frame *network.WebSocketFrame) string {
	if frame.Opcode != 2 {
		return frame.PayloadData
	}
	b, err := base64.StdEncoding.DecodeString(frame.PayloadData)
	if err != nil {
		return ""
	}
	data, err := decodePacket(b)
	if err != nil {
		return ""
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return string(encoded)
}

type authFrame struct {
	Opcode  int `json:"opcode"`
	Cmd     int `json:"cmd"`
	Seq     int `json:"seq"`
	Payload struct {
		DeviceID string          `json:"deviceId"`
		Token    string          `json:"token"`
		Error    json.RawMessage `json:"error"`
	} `json:"payload"`
}

type capturedConnection struct {
	session Session
	seq     int
	pending bool
}

// Сопоставляем deviceId, токен и подтверждение только внутри одного соединения.
type sessionCapture struct {
	mu          sync.Mutex
	connections map[string]*capturedConnection
}

func newSessionCapture() *sessionCapture {
	return &sessionCapture{connections: make(map[string]*capturedConnection)}
}

func (c *sessionCapture) created(id, address string) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "wss" || (u.Hostname() != "api.oneme.ru" && u.Hostname() != "ws-api.oneme.ru") || u.Path != "/websocket" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connections[id] = &capturedConnection{}
}

func (c *sessionCapture) closed(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.connections, id)
}

func (c *sessionCapture) sent(id, data string) {
	var frame authFrame
	if json.Unmarshal([]byte(data), &frame) != nil || frame.Cmd != 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	conn := c.connections[id]
	if conn == nil {
		return
	}
	switch frame.Opcode {
	case 6:
		conn.session.DeviceID = frame.Payload.DeviceID
	case 19:
		conn.session.Token = frame.Payload.Token
		conn.seq = frame.Seq
		conn.pending = true
	}
}

func (c *sessionCapture) received(id, data string) *Session {
	var frame authFrame
	if json.Unmarshal([]byte(data), &frame) != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	conn := c.connections[id]
	if conn == nil || !conn.pending || frame.Opcode != 19 || frame.Seq != conn.seq {
		return nil
	}
	conn.pending = false
	if frame.Cmd != 1 || (len(frame.Payload.Error) > 0 && string(frame.Payload.Error) != "null") || conn.session.validate() != nil {
		return nil
	}
	s := conn.session
	return &s
}
