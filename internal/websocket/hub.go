package websocket

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// Allow connections from any origin in development
		// In production, you should check the origin properly
		return true
	},
}

// NotificationType represents different types of notifications
type NotificationType string

const (
	NotificationEventApproved NotificationType = "event_approved"
	NotificationEventDeclined NotificationType = "event_declined"
	NotificationEventSubmitted NotificationType = "event_submitted"
	NotificationWithdrawalProcessed NotificationType = "withdrawal_processed"
	NotificationTeamInvite NotificationType = "team_invite"
)

// Notification represents a real-time notification
type Notification struct {
	ID       uuid.UUID        `json:"id"`
	Type     NotificationType `json:"type"`
	Title    string           `json:"title"`
	Message  string           `json:"message"`
	Data     interface{}      `json:"data,omitempty"`
	UserID   uuid.UUID        `json:"user_id"`
	Read     bool             `json:"read"`
	CreateAt string           `json:"created_at"`
}

// Client represents a WebSocket client
type Client struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Conn   *websocket.Conn
	Send   chan []byte
	Hub    *Hub
}

// Hub maintains active clients and broadcasts messages
type Hub struct {
	clients    map[*Client]bool
	userClients map[uuid.UUID][]*Client
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	mutex      sync.RWMutex
}

// NewHub creates a new WebSocket hub
func NewHub() *Hub {
	return &Hub{
		clients:     make(map[*Client]bool),
		userClients: make(map[uuid.UUID][]*Client),
		broadcast:   make(chan []byte),
		register:    make(chan *Client),
		unregister:  make(chan *Client),
	}
}

// Run starts the hub
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mutex.Lock()
			h.clients[client] = true
			if h.userClients[client.UserID] == nil {
				h.userClients[client.UserID] = make([]*Client, 0)
			}
			h.userClients[client.UserID] = append(h.userClients[client.UserID], client)
			h.mutex.Unlock()
			log.Printf("Client %s connected for user %s", client.ID, client.UserID)

		case client := <-h.unregister:
			h.mutex.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.Send)
				
				// Remove from user clients
				userClients := h.userClients[client.UserID]
				for i, c := range userClients {
					if c.ID == client.ID {
						h.userClients[client.UserID] = append(userClients[:i], userClients[i+1:]...)
						break
					}
				}
				
				// Clean up empty user client list
				if len(h.userClients[client.UserID]) == 0 {
					delete(h.userClients, client.UserID)
				}
			}
			h.mutex.Unlock()
			log.Printf("Client %s disconnected for user %s", client.ID, client.UserID)

		case message := <-h.broadcast:
			h.mutex.RLock()
			for client := range h.clients {
				select {
				case client.Send <- message:
				default:
					close(client.Send)
					delete(h.clients, client)
				}
			}
			h.mutex.RUnlock()
		}
	}
}

// SendToUser sends a notification to a specific user
func (h *Hub) SendToUser(userID uuid.UUID, notification *Notification) {
	h.mutex.RLock()
	clients := h.userClients[userID]
	h.mutex.RUnlock()

	if len(clients) == 0 {
		log.Printf("No active clients for user %s", userID)
		return
	}

	message, err := json.Marshal(notification)
	if err != nil {
		log.Printf("Error marshaling notification: %v", err)
		return
	}

	for _, client := range clients {
		select {
		case client.Send <- message:
			log.Printf("Notification sent to client %s for user %s", client.ID, userID)
		default:
			log.Printf("Failed to send notification to client %s for user %s", client.ID, userID)
		}
	}
}

// HandleWebSocket handles WebSocket connections
func (h *Hub) HandleWebSocket(c *gin.Context) {
	// Get user ID from context (set by auth middleware)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	client := &Client{
		ID:     uuid.New(),
		UserID: userID.(uuid.UUID),
		Conn:   conn,
		Send:   make(chan []byte, 256),
		Hub:    h,
	}

	client.Hub.register <- client

	// Start goroutines for reading and writing
	go client.writePump()
	go client.readPump()
}

// readPump handles reading from the WebSocket connection
func (c *Client) readPump() {
	defer func() {
		c.Hub.unregister <- c
		c.Conn.Close()
	}()

	for {
		_, _, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}
	}
}

// writePump handles writing to the WebSocket connection
func (c *Client) writePump() {
	defer c.Conn.Close()

	for {
		select {
		case message, ok := <-c.Send:
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("WebSocket write error: %v", err)
				return
			}
		}
	}
}
