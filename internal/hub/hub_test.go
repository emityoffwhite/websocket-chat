package hub

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/emityoffwhite/ws-chat/internal/model"
)

func newTestHub() *Hub {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(logger)
	go h.Run()
	return h
}

func TestHub_RoomNames_EmptyInitially(t *testing.T) {
	h := newTestHub()

	rooms := h.RoomNames()
	if len(rooms) != 0 {
		t.Errorf("RoomNames() on fresh hub = %v, want empty", rooms)
	}
}

// TestHub_BroadcastWithoutClients_DoesNotBlock проверяет, что отправка
// в Hub.broadcast не блокируется и не паникует, даже если в комнате нет
// ни одного клиента (например, все уже отключились). Это регрессионный тест
// на устойчивость диспетчерской горутины Run() к "осиротевшим" сообщениям.
func TestHub_BroadcastWithoutClients_DoesNotBlock(t *testing.T) {
	h := newTestHub()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			h.broadcast <- model.NewChatMessage("empty-room", "tester", "msg")
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("broadcasting to a room with no clients should not block Run()")
	}

	// RoomNames всё ещё должен отвечать - подтверждает, что Run() не залип.
	rooms := h.RoomNames()
	if len(rooms) != 0 {
		t.Errorf("RoomNames() = %v, want empty (no client ever registered)", rooms)
	}
}

func TestHub_RoomNames_ConcurrentCalls(t *testing.T) {
	h := newTestHub()

	// Несколько одновременных вызовов RoomNames() из разных горутин не должны
	// приводить к гонке данных или дедлоку - statsRequest канал должен
	// корректно обрабатывать конкурентные запросы один за другим.
	done := make(chan struct{})
	for i := 0; i < 20; i++ {
		go func() {
			h.RoomNames()
			done <- struct{}{}
		}()
	}

	for i := 0; i < 20; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("concurrent RoomNames() calls timed out")
		}
	}
}
