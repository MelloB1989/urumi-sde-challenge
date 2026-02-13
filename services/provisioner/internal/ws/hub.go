package ws

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gofiber/websocket/v2"
)

type MessageType string

const (
	MsgLog      MessageType = "log"
	MsgStatus   MessageType = "status"
	MsgError    MessageType = "error"
	MsgComplete MessageType = "complete"
	MsgProgress MessageType = "progress"
	MsgPing     MessageType = "ping"
	MsgPong     MessageType = "pong"

	pingInterval   = 30 * time.Second
	writeTimeout   = 10 * time.Second
	maxMessageSize = 512
)

type Message struct {
	Type      MessageType `json:"type"`
	StoreID   string      `json:"store_id"`
	Payload   string      `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
}

type client struct {
	conn    *websocket.Conn
	storeID string
	userID  string
	send    chan []byte
	hub     *Hub
	done    chan struct{}
	once    sync.Once
}

type Hub struct {
	mu         sync.RWMutex
	stores     map[string]map[*client]struct{}
	register   chan *client
	unregister chan *client
	broadcast  chan Message
	done       chan struct{}
}

var (
	globalHub *Hub
	hubOnce   sync.Once
)

func GetHub() *Hub {
	hubOnce.Do(func() {
		globalHub = NewHub()
		go globalHub.Run()
	})
	return globalHub
}

func NewHub() *Hub {
	return &Hub{
		stores:     make(map[string]map[*client]struct{}),
		register:   make(chan *client, 64),
		unregister: make(chan *client, 64),
		broadcast:  make(chan Message, 256),
		done:       make(chan struct{}),
	}
}

func (h *Hub) Run() {
	for {
		select {
		case c := <-h.register:
			h.mu.Lock()
			if h.stores[c.storeID] == nil {
				h.stores[c.storeID] = make(map[*client]struct{})
			}
			h.stores[c.storeID][c] = struct{}{}
			h.mu.Unlock()
			log.Printf("ws: client registered for store %s (user: %s)", c.storeID, c.userID)

		case c := <-h.unregister:
			h.mu.Lock()
			if clients, ok := h.stores[c.storeID]; ok {
				if _, exists := clients[c]; exists {
					delete(clients, c)
					c.close()
					if len(clients) == 0 {
						delete(h.stores, c.storeID)
					}
				}
			}
			h.mu.Unlock()
			log.Printf("ws: client unregistered for store %s (user: %s)", c.storeID, c.userID)

		case msg := <-h.broadcast:
			data, err := json.Marshal(msg)
			if err != nil {
				log.Printf("ws: failed to marshal message: %v", err)
				continue
			}
			h.mu.RLock()
			clients := h.stores[msg.StoreID]
			for c := range clients {
				select {
				case c.send <- data:
				default:
					go func(cl *client) {
						h.unregister <- cl
					}(c)
				}
			}
			h.mu.RUnlock()

		case <-h.done:
			h.mu.Lock()
			for storeID, clients := range h.stores {
				for c := range clients {
					c.close()
				}
				delete(h.stores, storeID)
			}
			h.mu.Unlock()
			return
		}
	}
}

func (h *Hub) Stop() {
	close(h.done)
}

func (h *Hub) BroadcastLog(storeID, message string) {
	h.broadcast <- Message{
		Type:      MsgLog,
		StoreID:   storeID,
		Payload:   message,
		Timestamp: time.Now(),
	}
}

func (h *Hub) BroadcastStatus(storeID, status string) {
	h.broadcast <- Message{
		Type:      MsgStatus,
		StoreID:   storeID,
		Payload:   status,
		Timestamp: time.Now(),
	}
}

func (h *Hub) BroadcastError(storeID, errMsg string) {
	h.broadcast <- Message{
		Type:      MsgError,
		StoreID:   storeID,
		Payload:   errMsg,
		Timestamp: time.Now(),
	}
}

func (h *Hub) BroadcastComplete(storeID, message string) {
	h.broadcast <- Message{
		Type:      MsgComplete,
		StoreID:   storeID,
		Payload:   message,
		Timestamp: time.Now(),
	}
}

func (h *Hub) BroadcastProgress(storeID, message string) {
	h.broadcast <- Message{
		Type:      MsgProgress,
		StoreID:   storeID,
		Payload:   message,
		Timestamp: time.Now(),
	}
}

func (h *Hub) SubscriberCount(storeID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.stores[storeID])
}

func (h *Hub) HandleConnection(conn *websocket.Conn, storeID, userID string) {
	c := &client{
		conn:    conn,
		storeID: storeID,
		userID:  userID,
		send:    make(chan []byte, 64),
		hub:     h,
		done:    make(chan struct{}),
	}

	h.register <- c

	go c.writePump()
	c.readPump()
}

func (c *client) close() {
	c.once.Do(func() {
		close(c.done)
		close(c.send)
	})
}

func (c *client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)

	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("ws: read error for store %s: %v", c.storeID, err)
			}
			return
		}

		var incoming struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(msg, &incoming) == nil && incoming.Type == string(MsgPing) {
			pong, _ := json.Marshal(Message{
				Type:      MsgPong,
				StoreID:   c.storeID,
				Timestamp: time.Now(),
			})
			select {
			case c.send <- pong:
			default:
			}
		}
	}
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingInterval)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				log.Printf("ws: write error for store %s: %v", c.storeID, err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}

		case <-c.done:
			return
		}
	}
}
