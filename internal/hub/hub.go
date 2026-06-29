// Package hub реализует паттерн Hub для WebSocket-чата: единственная
// горутина-диспетчер владеет всем состоянием (клиенты, комнаты, история),
// а все остальные горутины (по одной на чтение и запись на каждого клиента)
// общаются с ней исключительно через каналы. Это избавляет от необходимости
// защищать состояние мьютексами вручную в каждом месте - доступ к мапам
// происходит только внутри Run(), которая выполняется в одной горутине.
package hub

import (
	"log/slog"

	"github.com/emityoffwhite/ws-chat/internal/model"
)

// historyLimit - сколько последних сообщений хранится в памяти на комнату
// и отдаётся новому участнику при входе.
const historyLimit = 50

// statsQuery - запрос на чтение списка комнат из внешнего кода (HTTP-хендлер),
// выполняемый через канал, чтобы не читать карту rooms напрямую из другой горутины.
type statsQuery struct {
	respond chan []string
}

// Hub держит список клиентов по комнатам и маршрутизирует сообщения между ними.
type Hub struct {
	rooms   map[string]map[*Client]bool
	history map[string][]model.Message

	register     chan *Client
	unregister   chan *Client
	broadcast    chan model.Message
	statsRequest chan statsQuery

	logger *slog.Logger
}

// New создаёт новый Hub. Hub нужно запустить в отдельной горутине через Run().
func New(logger *slog.Logger) *Hub {
	return &Hub{
		rooms:        make(map[string]map[*Client]bool),
		history:      make(map[string][]model.Message),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		broadcast:    make(chan model.Message),
		statsRequest: make(chan statsQuery),
		logger:       logger,
	}
}

// Run запускает основной цикл диспетчера. Блокирующий вызов - предполагается
// запуск в отдельной горутине: go hub.Run().
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.handleRegister(client)

		case client := <-h.unregister:
			h.handleUnregister(client)

		case msg := <-h.broadcast:
			h.handleBroadcast(msg)

		case query := <-h.statsRequest:
			h.handleStatsRequest(query)
		}
	}
}

func (h *Hub) handleRegister(client *Client) {
	if h.rooms[client.room] == nil {
		h.rooms[client.room] = make(map[*Client]bool)
	}
	h.rooms[client.room][client] = true

	h.logger.Info("client joined", "room", client.room, "username", client.username)

	// Новый участник получает последние сообщения комнаты, чтобы видеть контекст
	// разговора, а не подключаться к пустому экрану.
	for _, msg := range h.history[client.room] {
		select {
		case client.send <- msg:
		default:
			// Буфер клиента уже полон сообщениями из истории - крайне маловероятно
			// для только что подключившегося клиента, но не блокируем Hub в любом случае.
		}
	}

	joinMsg := model.NewSystemMessage(client.room, client.username, client.username+" присоединился к комнате", "join")
	h.appendHistory(client.room, joinMsg)
	h.broadcastToRoom(client.room, joinMsg, client)
}

func (h *Hub) handleUnregister(client *Client) {
	clients, ok := h.rooms[client.room]
	if !ok {
		return
	}
	if _, ok := clients[client]; !ok {
		return
	}

	delete(clients, client)
	close(client.send)

	if len(clients) == 0 {
		delete(h.rooms, client.room)
	}

	h.logger.Info("client left", "room", client.room, "username", client.username)

	leaveMsg := model.NewSystemMessage(client.room, client.username, client.username+" покинул комнату", "leave")
	h.appendHistory(client.room, leaveMsg)
	h.broadcastToRoom(client.room, leaveMsg, nil)
}

func (h *Hub) handleBroadcast(msg model.Message) {
	h.appendHistory(msg.Room, msg)
	h.broadcastToRoom(msg.Room, msg, nil)
}

func (h *Hub) handleStatsRequest(query statsQuery) {
	names := make([]string, 0, len(h.rooms))
	for room := range h.rooms {
		names = append(names, room)
	}
	query.respond <- names
}

// broadcastToRoom рассылает сообщение всем клиентам комнаты, кроме exclude (если задан).
// Использует неблокирующую отправку (select/default): если буфер клиента переполнен,
// клиент считается медленным/зависшим и принудительно отключается, а не блокирует
// рассылку всем остальным участникам комнаты.
func (h *Hub) broadcastToRoom(room string, msg model.Message, exclude *Client) {
	for client := range h.rooms[room] {
		if client == exclude {
			continue
		}
		select {
		case client.send <- msg:
		default:
			h.logger.Warn("client send buffer full, dropping connection", "username", client.username, "room", room)
			go func(c *Client) { h.unregister <- c }(client)
		}
	}
}

func (h *Hub) appendHistory(room string, msg model.Message) {
	h.history[room] = append(h.history[room], msg)
	if len(h.history[room]) > historyLimit {
		h.history[room] = h.history[room][len(h.history[room])-historyLimit:]
	}
}

// RoomNames возвращает список названий всех активных комнат (с хотя бы одним клиентом).
// Безопасен для вызова из любой горутины: реальное чтение карты rooms происходит
// только внутри Run(), сюда отправляется лишь запрос через канал.
func (h *Hub) RoomNames() []string {
	resultCh := make(chan []string)
	h.statsRequest <- statsQuery{respond: resultCh}
	return <-resultCh
}
