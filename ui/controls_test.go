package ui

import (
	"encoding/json"
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func TestKeyBindingsJSON(t *testing.T) {
	s := defaultSettings()
	s.Keys[1][actionA] = glfw.KeyF
	s.Keys[0][actionSelect] = glfw.KeyUnknown
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got := defaultSettings()
	if err := json.Unmarshal(data, got); err != nil {
		t.Fatal(err)
	}
	if got.Keys != s.Keys {
		t.Errorf("round trip: got %v, want %v", got.Keys, s.Keys)
	}
}

func TestKeyBindingsMissingKeepDefaults(t *testing.T) {
	// settings from before key bindings, and a partial player 2
	s := defaultSettings()
	err := json.Unmarshal([]byte(`{"volume": 0.5, "keys": [{}, {"start": 32, "bogus": 1, "a": 99999}]}`), s)
	if err != nil {
		t.Fatal(err)
	}
	want := defaultKeys
	want[1][actionStart] = glfw.KeySpace
	if s.Keys != want {
		t.Errorf("got %v, want %v", s.Keys, want)
	}
}

func TestBindSwapsConflicts(t *testing.T) {
	s := defaultSettings()
	// give player 2's A the key of player 1's B
	s.bind(1, actionA, glfw.KeyX)
	if s.Keys[1][actionA] != glfw.KeyX {
		t.Errorf("player 2 A = %v", s.Keys[1][actionA])
	}
	if s.Keys[0][actionB] != defaultKeys[1][actionA] {
		t.Errorf("player 1 B = %v, want player 2's old A key", s.Keys[0][actionB])
	}
	// rebinding to the same key changes nothing
	before := s.Keys
	s.bind(0, actionUp, s.Keys[0][actionUp])
	if s.Keys != before {
		t.Error("rebinding the same key changed bindings")
	}
}

func TestDefaultKeysAreFree(t *testing.T) {
	seen := map[glfw.Key]bool{}
	for _, keys := range defaultKeys {
		for _, k := range keys {
			if seen[k] || reservedKey(k) {
				t.Errorf("default key %s is duplicated or reserved", keyName(k))
			}
			seen[k] = true
		}
	}
}
