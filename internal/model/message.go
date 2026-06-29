package model

import "time"

// Message представляет одно сообщение в комнате чата.
type Message struct {
	Room      string    `json:"room"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"` // "message", "join", "leave"
}

// NewChatMessage создаёт обычное текстовое сообщение от пользователя.
func NewChatMessage(room, username, text string) Message {
	return Message{
		Room:      room,
		Username:  username,
		Text:      text,
		Timestamp: time.Now(),
		Type:      "message",
	}
}

// NewSystemMessage создаёт системное сообщение (вход/выход пользователя из комнаты).
func NewSystemMessage(room, username, text, msgType string) Message {
	return Message{
		Room:      room,
		Username:  username,
		Text:      text,
		Timestamp: time.Now(),
		Type:      msgType,
	}
}
