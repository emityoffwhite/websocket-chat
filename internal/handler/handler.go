package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"

	"github.com/emityoffwhite/ws-chat/internal/hub"
)

// upgrader конфигурирует параметры перехода с HTTP на WebSocket-протокол.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// CheckOrigin разрешает подключения с любого origin - приемлемо для пет-проекта
	// и локальной разработки. На проде здесь должна быть проверка конкретных доменов,
	// иначе любой сторонний сайт может открыть WebSocket-соединение от имени пользователя.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Handler группирует HTTP-обработчики чата.
type Handler struct {
	hub    *hub.Hub
	logger *slog.Logger
	webDir string
}

// NewHandler создаёт Handler с переданным Hub. webDir - путь к директории
// со статическим веб-клиентом (index.html); если пусто, веб-клиент не отдаётся.
func NewHandler(h *hub.Hub, logger *slog.Logger, webDir string) *Handler {
	return &Handler{hub: h, logger: logger, webDir: webDir}
}

// Routes возвращает настроенный http.Handler со всеми маршрутами.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ws", h.handleWebSocket)
	mux.HandleFunc("GET /api/v1/rooms", h.handleRooms)
	mux.HandleFunc("GET /healthz", h.handleHealth)

	if h.webDir != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(h.webDir)))
	}

	return mux
}

// handleWebSocket выполняет upgrade HTTP-соединения до WebSocket и запускает
// чтение/запись для нового клиента. Ожидает query-параметры room и username.
func (h *Handler) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	room := r.URL.Query().Get("room")
	username := r.URL.Query().Get("username")

	if room == "" || username == "" {
		http.Error(w, "room and username query parameters are required", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Error("websocket upgrade failed", "error", err)
		return
	}

	client := hub.NewClient(conn, h.hub, room, username)
	client.Run() // блокируется до отключения клиента
}

func (h *Handler) handleRooms(w http.ResponseWriter, _ *http.Request) {
	rooms := h.hub.RoomNames()
	writeJSON(w, http.StatusOK, map[string]any{"rooms": rooms})
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
