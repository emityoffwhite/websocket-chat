package model

import "testing"

func TestNewChatMessage(t *testing.T) {
	msg := NewChatMessage("general", "alice", "hello")

	if msg.Room != "general" || msg.Username != "alice" || msg.Text != "hello" {
		t.Errorf("unexpected message fields: %+v", msg)
	}
	if msg.Type != "message" {
		t.Errorf("Type = %q, want %q", msg.Type, "message")
	}
	if msg.Timestamp.IsZero() {
		t.Error("Timestamp should be set, got zero value")
	}
}

func TestNewSystemMessage(t *testing.T) {
	msg := NewSystemMessage("general", "alice", "alice joined", "join")

	if msg.Type != "join" {
		t.Errorf("Type = %q, want %q", msg.Type, "join")
	}
	if msg.Username != "alice" {
		t.Errorf("Username = %q, want %q", msg.Username, "alice")
	}
}
