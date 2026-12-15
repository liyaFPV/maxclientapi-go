package maxclientapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	qrcode "github.com/skip2/go-qrcode"
)

// LoginOptions задаёт адрес страницы входа. Для сервера укажите ListenAddress
// и PublicURL (публичный HTTPS-адрес reverse proxy либо адрес SSH-туннеля).
type LoginOptions struct {
	ListenAddress string        // По умолчанию 127.0.0.1:0.
	PublicURL     string        // Например https://login.example.com; без пути.
	Timeout       time.Duration // По умолчанию 5 минут.
}

// Login предоставляет одноразовую ссылку и результат входа.
// После использования вызовите Close. Один объект соответствует одному аккаунту.
type Login struct {
	URL     string
	cancel  context.CancelFunc
	done    chan struct{}
	session *Session
	err     error
}

// Wait ожидает подтверждения QR в приложении MAX. Секреты возвращаются только
// вызывающему Go-коду, не посетителю страницы. Можно вызывать несколько раз.
func (l *Login) Wait(ctx context.Context) (*Session, error) {
	select {
	case <-l.done:
		if l.session == nil {
			return nil, l.err
		}
		s := *l.session
		return &s, l.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close отменяет вход и останавливает HTTP-сервер.
func (l *Login) Close() { l.cancel() }

// LoginMax создаёт страницу с QR-кодом и возвращает ссылку на неё.
// Браузер на сервере не нужен. Ссылка секретная: не публикуйте её.
func LoginMax(ctx context.Context, options LoginOptions) (*Login, error) {
	address := options.ListenAddress
	if address == "" {
		address = "127.0.0.1:0"
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	base := strings.TrimRight(options.PublicURL, "/")
	if base != "" {
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("PublicURL must be an http(s) origin without a path")
		}
	}
	secret, err := randomID(32)
	if err != nil {
		return nil, err
	}
	device, err := randomID(16)
	if err != nil {
		return nil, err
	}
	// UUID v4, как deviceId web-клиента.
	device = device[:12] + "4" + device[13:16] + "8" + device[17:]
	device = device[:8] + "-" + device[8:12] + "-" + device[12:16] + "-" + device[16:20] + "-" + device[20:]
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	if base == "" {
		host, port, _ := net.SplitHostPort(listener.Addr().String())
		if host == "0.0.0.0" || host == "::" {
			listener.Close()
			return nil, errors.New("PublicURL required for a wildcard listen address")
		}
		base = "http://" + net.JoinHostPort(host, port)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	l := &Login{URL: base + "/login/" + secret, cancel: cancel, done: make(chan struct{})}
	page := &loginPage{status: "Подготовка QR-кода…"}
	server := &http.Server{Handler: page.handler("/login/" + secret), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	go func() { <-ctx.Done(); server.Close() }()
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cancel()
		}
	}()
	go func() {
		defer close(l.done)
		l.session, l.err = runQRLogin(ctx, device, page, DefaultWebSocketURL)
		page.mu.Lock()
		if l.err != nil {
			page.status = "Вход не завершён. Запустите вход заново."
		} else {
			page.status = "Вход выполнен. Можно закрыть страницу."
		}
		page.png = nil
		page.mu.Unlock()
		// Страница результата остаётся до Close или общего таймаута.
	}()
	return l, nil
}

func randomID(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type loginPage struct {
	mu     sync.Mutex
	status string
	png    []byte
}

var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html><html lang="ru"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="refresh" content="3"><title>Вход в MAX</title><body><main><h1>Вход в MAX</h1><p>Откройте сканер QR в приложении MAX и подтвердите вход в свой аккаунт.</p><p>Подтверждение даст программе, которая выдала эту ссылку, доступ к вашему аккаунту. Продолжайте, только если доверяете ей.</p><h2>{{.Status}}</h2>{{if .QR}}<img src="{{.Image}}" width="320" height="320" alt="QR-код входа MAX">{{end}}<p>Не передавайте эту ссылку другим людям.</p></main></body></html>`))

func (p *loginPage) handler(path string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.URL.Path != path && r.URL.Path != path+"/qr.png" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if r.URL.Path == path+"/qr.png" {
			if len(p.png) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write(p.png)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		loginTemplate.Execute(w, struct {
			Status, Image string
			QR            bool
		}{p.status, path + "/qr.png", len(p.png) > 0})
	})
}

// Один последовательный RPC-поток; отмена контекста закрывает сокет.
type qrRPC struct {
	ws  *websocket.Conn
	seq int
}

func (r *qrRPC) call(ctx context.Context, opcode int, payload interface{}, out interface{}) error {
	r.seq++
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	r.ws.SetWriteDeadline(deadline)
	packet, err := encodePacket(0, r.seq, opcode, payload)
	if err != nil {
		return err
	}
	if err := r.ws.WriteMessage(websocket.BinaryMessage, packet); err != nil {
		return err
	}
	r.ws.SetReadDeadline(deadline)
	for {
		var response struct {
			Cmd, Seq, Opcode int
			Payload          json.RawMessage
		}
		data, err := readPacket(r.ws)
		if err != nil {
			return fmt.Errorf("MAX response to opcode %d: %w", opcode, err)
		}
		encoded, err := json.Marshal(data)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(encoded, &response); err != nil {
			return err
		}
		if response.Cmd == 0 && response.Opcode == 1 {
			ack, err := encodePacket(1, response.Seq, 1, nil)
			if err != nil {
				return err
			}
			if err := r.ws.WriteMessage(websocket.BinaryMessage, ack); err != nil {
				return err
			}
			continue
		}
		if response.Seq != r.seq || response.Opcode != opcode {
			continue
		}
		var check struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(response.Payload, &check) != nil {
			return errors.New("invalid MAX response")
		}
		if response.Cmd != 1 || (len(check.Error) > 0 && string(check.Error) != "null") {
			return fmt.Errorf("MAX rejected login request (opcode %d)", opcode)
		}
		if out != nil {
			return json.Unmarshal(response.Payload, out)
		}
		return nil
	}
}

func runQRLogin(ctx context.Context, device string, page *loginPage, endpoint string) (*Session, error) {
	headers := http.Header{"Origin": {"https://web.max.ru"}, "User-Agent": {NewChatClient("", "").UserAgent}}
	ws, response, err := websocket.DefaultDialer.DialContext(ctx, endpoint, headers)
	if response != nil && response.Body != nil {
		response.Body.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("connect MAX: %w", err)
	}
	defer ws.Close()
	ws.SetReadLimit(4 << 20)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-ctx.Done():
			ws.Close()
		case <-finished:
		}
	}()
	rpc := &qrRPC{ws: ws}
	client := NewChatClient("", device)
	err = rpc.call(ctx, 6, map[string]interface{}{"deviceId": device, "userAgent": map[string]interface{}{
		"deviceType": "WEB", "pushDeviceType": "WEBPUSH", "isPwa": false, "locale": "ru", "deviceLocale": "ru", "osVersion": client.OSVersion, "deviceName": client.DeviceName, "headerUserAgent": client.HeaderUserAgent, "appVersion": "26.12.4", "screen": "1080x1920 1.0x", "timezone": "Europe/Moscow",
	}, "clientSessionId": time.Now().UnixMilli()}, nil)
	if err != nil {
		return nil, err
	}
	var qr struct {
		QRLink          string `json:"qrLink"`
		TrackID         string `json:"trackId"`
		ExpiresAt       int64  `json:"expiresAt"`
		PollingInterval int64  `json:"pollingInterval"`
	}
	if err := rpc.call(ctx, 288, map[string]interface{}{}, &qr); err != nil {
		return nil, err
	}
	if qr.QRLink == "" || qr.TrackID == "" || qr.ExpiresAt <= time.Now().UnixMilli() {
		return nil, errors.New("MAX returned invalid or expired QR")
	}
	png, err := qrcode.Encode(qr.QRLink, qrcode.Medium, 320)
	if err != nil {
		return nil, err
	}
	page.mu.Lock()
	page.png = png
	page.status = "Отсканируйте QR-код"
	page.mu.Unlock()
	interval := time.Duration(qr.PollingInterval) * time.Millisecond
	if interval < time.Second {
		interval = time.Second
	}
	if interval > 10*time.Second {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if time.Now().UnixMilli() >= qr.ExpiresAt {
			return nil, errors.New("MAX QR expired; start a new login")
		}
		var status struct {
			Status struct {
				LoginAvailable bool `json:"loginAvailable"`
			} `json:"status"`
		}
		if err := rpc.call(ctx, 289, map[string]string{"trackId": qr.TrackID}, &status); err != nil {
			return nil, err
		}
		if status.Status.LoginAvailable {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
	var result struct {
		TokenAttrs struct {
			Login struct {
				Token string `json:"token"`
			} `json:"LOGIN"`
		} `json:"tokenAttrs"`
		PasswordChallenge json.RawMessage `json:"passwordChallenge"`
	}
	if err := rpc.call(ctx, 291, map[string]string{"trackId": qr.TrackID}, &result); err != nil {
		return nil, err
	}
	if len(result.PasswordChallenge) > 0 && string(result.PasswordChallenge) != "null" {
		return nil, errors.New("MAX requires a 2FA password; QR login with 2FA is not supported yet")
	}
	s := &Session{Token: result.TokenAttrs.Login.Token, DeviceID: device}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return s, nil
}
