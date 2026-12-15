package maxclientapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	want := Session{Token: "secret", DeviceID: "device"}
	for i := 0; i < 2; i++ {
		if err := want.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LoadSession(path)
	if err != nil || *got != want {
		t.Fatalf("session round trip failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unsafe permissions: %v", info.Mode())
	}
	client, err := NewChatClientFromSession(path, WithDebug(true))
	if err != nil || client.Token != want.Token || client.DeviceID != want.DeviceID || !client.debug {
		t.Fatal("client session/options not applied")
	}
}

func TestInvalidSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	if _, err := LoadSession(path); err == nil {
		t.Fatal("accepted missing file")
	}
	for _, data := range []string{`broken`, `{}`, `{"token":"secret"}`, `{"token":" ","device_id":"device"}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSession(path); err == nil {
			t.Fatal("accepted invalid session")
		}
	}
	if err := (Session{}).Save(path); err == nil {
		t.Fatal("saved empty session")
	}
}
