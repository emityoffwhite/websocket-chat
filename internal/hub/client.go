package hub

import (
	"strings"

	"github.com/gorilla/websocket"

	"github.com/emityoffwhite/ws-chat/internal/model"
)

// sendBufferSize - размер буфера канала исходящих сообщений на клиента.
// Если клиент медленно читает (медленная сеть), сообщения копятся в буфере,
// а не блокируют Hub. При переполнении буфера соединение принудительно закрывается -
// это защищает Hub от одного медленного клиента, тормозящего всех остальных.
const sendBufferSize = 256

// Client представляет одно активное WebSocket-подключение пользователя к чату.
type Client struct {
	conn     *websocket.Conn
	hub      *Hub
	room     string
	username string

	// send - буферизованный канал исходящих сообщений. writePump читает из него
	// и пишет в соединение; это единственный писатель в conn, что и требуется
	// гарантией gorilla/websocket (запись не потокобезопасна сама по себе).
	send chan model.Message
}

// NewClient создаёт нового клиента для конкретного соединения, комнаты и хаба.
func NewClient(conn *websocket.Conn, hub *Hub, room, username string) *Client {
	return &Client{
		conn:     conn,
		hub:      hub,
		room:     room,
		username: username,
		send:     make(chan model.Message, sendBufferSize),
	}
}

// Run запускает чтение и запись для этого клиента и блокируется до отключения.
// readPump выполняется в вызывающей горутине (обычно это горутина HTTP-хендлера
// после успешного upgrade), writePump - в отдельной горутине, как и предписывает
// gorilla/websocket: ровно один читатель и ровно один писатель на соединение.
func (c *Client) Run() {
	c.hub.register <- c

	done := make(chan struct{})
	go func() {
		c.writePump()
		close(done)
	}()

	c.readPump()

	c.hub.unregister <- c
	<-done
}

// readPump читает входящие сообщения от клиента и передаёт их в Hub на рассылку.
// Завершается, когда соединение закрывается (ошибка чтения) - это единственный
// надёжный способ узнать об отключении клиента в gorilla/websocket.
func (c *Client) readPump() {
	for {
		var incoming struct {
			Text string `json:"text"`
		}
		if err := c.conn.ReadJSON(&incoming); err != nil {
			return
		}

		text := strings.TrimSpace(incoming.Text)
		if text == "" {
			continue
		}

		c.hub.broadcast <- model.NewChatMessage(c.room, c.username, text)
	}
}

// writePump читает из канала send и пишет в WebSocket-соединение.
// Завершается, когда Hub закрывает канал send (после unregister).
func (c *Client) writePump() {
	for msg := range c.send {
		if err := c.conn.WriteJSON(msg); err != nil {
			return
		}
	}
	// Канал закрыт Hub'ом - отправляем close-фрейм и закрываем соединение корректно.
	_ = c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	_ = c.conn.Close()
}
