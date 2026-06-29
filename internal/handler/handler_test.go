package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/emityoffwhite/ws-chat/internal/hub"
)

// testServer запускает Hub в отдельной горутине и оборачивает Handler
// в httptest.Server, возвращая ws:// URL для подключения тестовых клиентов.
func testServer(t *testing.T) string {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := hub.New(logger)
	go h.Run()

	hd := NewHandler(h, logger, "")
	srv := httptest.NewServer(hd.Routes())
	t.Cleanup(srv.Close)

	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// connectClient подключается к серверу как WebSocket-клиент с заданным room/username.
func connectClient(t *testing.T, baseURL, room, username string) *websocket.Conn {
	t.Helper()

	u, err := url.Parse(baseURL + "/ws")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := u.Query()
	q.Set("room", room)
	q.Set("username", username)
	u.RawQuery = q.Encode()

	conn, resp, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer resp.Body.Close()

	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Logf("connection close: %v", err)
		}
	})

	return conn
}

type incomingMessage struct {
	Room      string    `json:"room"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
}

func readMessage(t *testing.T, conn *websocket.Conn) incomingMessage {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	var msg incomingMessage
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read message: %v", err)
	}
	return msg
}

func TestChat_BroadcastBetweenClients(t *testing.T) {
	baseURL := testServer(t)

	alice := connectClient(t, baseURL, "general", "alice")
	time.Sleep(50 * time.Millisecond) // даём Hub время обработать register alice

	bob := connectClient(t, baseURL, "general", "bob")

	// alice должна узнать о присоединении bob, но не получать уведомление о собственном входе.
	joinMsg := readMessage(t, alice)
	if joinMsg.Type != "join" || joinMsg.Username != "bob" {
		t.Fatalf("expected join notification about bob, got %+v", joinMsg)
	}

	if err := bob.WriteJSON(map[string]string{"text": "hello from bob"}); err != nil {
		t.Fatalf("bob write: %v", err)
	}

	chatMsg := readMessage(t, alice)
	if chatMsg.Type != "message" || chatMsg.Username != "bob" || chatMsg.Text != "hello from bob" {
		t.Fatalf("expected bob's chat message, got %+v", chatMsg)
	}
}

func TestChat_ClientDoesNotReceiveOwnJoinNotification(t *testing.T) {
	baseURL := testServer(t)

	alice := connectClient(t, baseURL, "general", "alice")

	if err := alice.WriteJSON(map[string]string{"text": "first message"}); err != nil {
		t.Fatalf("alice write: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	charlie := connectClient(t, baseURL, "general", "charlie")

	// charlie должен увидеть в истории ровно одно join-уведомление (про alice),
	// а не два (что случилось бы, если бы alice получала уведомление о собственном входе
	// и это уведомление попало бы в общую историю комнаты).
	joinCount := 0
	sawChatMessage := false
	for i := 0; i < 5; i++ {
		if err := charlie.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatalf("set read deadline: %v", err)
		}
		var msg incomingMessage
		if err := charlie.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "join":
			joinCount++
		case "message":
			if msg.Text == "first message" && msg.Username == "alice" {
				sawChatMessage = true
			}
		}
	}

	if joinCount != 1 {
		t.Errorf("expected exactly 1 join notification in history, got %d", joinCount)
	}
	if !sawChatMessage {
		t.Error("expected to find alice's chat message in history")
	}
}

func TestChat_HistoryDeliveredOnJoin(t *testing.T) {
	baseURL := testServer(t)

	alice := connectClient(t, baseURL, "history-room", "alice")
	for i := 0; i < 3; i++ {
		if err := alice.WriteJSON(map[string]string{"text": "msg"}); err != nil {
			t.Fatalf("alice write: %v", err)
		}
	}
	time.Sleep(100 * time.Millisecond)

	bob := connectClient(t, baseURL, "history-room", "bob")

	count := 0
	for i := 0; i < 5; i++ {
		if err := bob.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatalf("set read deadline: %v", err)
		}
		var msg incomingMessage
		if err := bob.ReadJSON(&msg); err != nil {
			break
		}
		if msg.Type == "message" {
			count++
		}
	}

	if count < 3 {
		t.Fatalf("expected bob to receive at least 3 history messages, got %d", count)
	}
}

func TestChat_LeaveNotification(t *testing.T) {
	baseURL := testServer(t)

	alice := connectClient(t, baseURL, "leave-room", "alice")
	time.Sleep(50 * time.Millisecond)

	bobURL, err := url.Parse(baseURL + "/ws")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := bobURL.Query()
	q.Set("room", "leave-room")
	q.Set("username", "bob")
	bobURL.RawQuery = q.Encode()

	bobConn, bobResp, err := websocket.DefaultDialer.Dial(bobURL.String(), nil)
	if err != nil {
		t.Fatalf("dial bob: %v", err)
	}
	defer bobResp.Body.Close()

	// alice получает join bob
	joinMsg := readMessage(t, alice)
	if joinMsg.Type != "join" {
		t.Fatalf("expected join message, got %+v", joinMsg)
	}

	if err := bobConn.Close(); err != nil {
		t.Fatalf("close bob connection: %v", err)
	}

	leaveMsg := readMessage(t, alice)
	if leaveMsg.Type != "leave" || leaveMsg.Username != "bob" {
		t.Fatalf("expected leave notification about bob, got %+v", leaveMsg)
	}
}

func TestChat_RoomsEndpointReflectsActiveRooms(t *testing.T) {
	baseURL := testServer(t)

	httpBaseURL := "http" + strings.TrimPrefix(baseURL, "ws")

	_ = connectClient(t, baseURL, "room-a", "alice")
	time.Sleep(50 * time.Millisecond)

	resp, err := http.Get(httpBaseURL + "/api/v1/rooms")
	if err != nil {
		t.Fatalf("GET /api/v1/rooms: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	var result struct {
		Rooms []string `json:"rooms"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	found := false
	for _, r := range result.Rooms {
		if r == "room-a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected 'room-a' in active rooms, got %v", result.Rooms)
	}
}

func TestChat_MissingQueryParams(t *testing.T) {
	baseURL := testServer(t)
	httpBaseURL := "http" + strings.TrimPrefix(baseURL, "ws")

	resp, err := http.Get(httpBaseURL + "/ws")
	if err != nil {
		t.Fatalf("GET /ws without params: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 400 {
		t.Errorf("status = %d, want 400 for missing room/username", resp.StatusCode)
	}
}
