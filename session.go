package maxclientapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Session содержит секретные данные пользовательской сессии MAX.
// Не публикуйте файл сессии: он даёт доступ к аккаунту.
type Session struct {
	Token    string `json:"token"`
	DeviceID string `json:"device_id"`
}

func (s Session) validate() error {
	if strings.TrimSpace(s.Token) == "" || strings.TrimSpace(s.DeviceID) == "" {
		return errors.New("session must contain token and device_id")
	}
	return nil
}

// Save сохраняет сессию атомарно с правами 0600 (только текущий пользователь).
// Каталог сессии должен уже существовать.
func (s Session) Save(path string) error {
	if err := s.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".max-session-*")
	if err != nil {
		return fmt.Errorf("create session file: %w", err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	return nil
}

// LoadSession читает сохранённую сессию. Не проверяет её срок действия на сервере.
func LoadSession(path string) (*Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// NewChatClient создаёт клиент из сессии без ручной передачи токена и deviceId.
func (s Session) NewChatClient(options ...Option) *ChatClient {
	return NewChatClient(s.Token, s.DeviceID, options...)
}

// NewChatClientFromSession загружает сессию для запуска без браузера.
func NewChatClientFromSession(path string, options ...Option) (*ChatClient, error) {
	s, err := LoadSession(path)
	if err != nil {
		return nil, err
	}
	return s.NewChatClient(options...), nil
}
