package websocket

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/timp4w/phi/internal/config"
	"github.com/timp4w/phi/internal/core/realtime"
)

func dialWS(t *testing.T, srv *httptest.Server) *gorillaws.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	conn, _, err := gorillaws.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return conn
}

func newTestServer(t *testing.T) (*WebSocketManagerImpl, *httptest.Server) {
	t.Helper()
	wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wm.Upgrade(w, r) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return wm, srv
}

func readMsg(t *testing.T, conn *gorillaws.Conn) realtime.Message {
	t.Helper()
	_, raw, err := conn.ReadMessage()
	require.NoError(t, err)
	var msg realtime.Message
	require.NoError(t, json.Unmarshal(raw, &msg))
	return msg
}

func TestWebSocket_Upgrade_SendsConnectedMessage(t *testing.T) {
	_, srv := newTestServer(t)
	conn := dialWS(t, srv)

	msg := readMsg(t, conn)
	assert.Equal(t, realtime.CONNECTED, msg.Type)
	assert.NotEmpty(t, msg.Message)
}

func TestWebSocket_Broadcast_NoClients(t *testing.T) {
	wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)
	err := wm.Broadcast(realtime.Message{Type: realtime.RESOURCE_SYNC, Message: "hello"})
	assert.NoError(t, err)
}

func TestWebSocket_SendMessage_ClientNotFound(t *testing.T) {
	wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)
	err := wm.SendMessage(realtime.Message{Type: realtime.RESOURCE_SYNC}, "nonexistent-id")
	assert.ErrorContains(t, err, "not found")
}

func TestWebSocket_SendMessage_ConcurrentRemovalDoesNotPanic(t *testing.T) {
	for range 1000 {
		wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)
		clientID := "client"
		wm.clientWriteChans[clientID] = make(chan [][]byte, 1)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = wm.SendMessage(realtime.Message{Type: realtime.RESOURCE_SYNC}, clientID)
		}()
		go func() {
			defer wg.Done()
			wm.lock.Lock()
			close(wm.clientWriteChans[clientID])
			delete(wm.clientWriteChans, clientID)
			wm.lock.Unlock()
		}()
		wg.Wait()
	}
}

func TestWebSocket_AddConnectionListener_CalledOnDisconnect(t *testing.T) {
	wm, srv := newTestServer(t)
	conn := dialWS(t, srv)

	// Read the CONNECTED message to get clientId
	msg := readMsg(t, conn)
	clientId := msg.Message.(string)

	closed := make(chan string, 1)
	wm.AddConnectionListener(realtime.Listener{
		ID: "test-listener",
		OnClose: func(id string) {
			closed <- id
		},
	})

	conn.Close()

	select {
	case id := <-closed:
		assert.Equal(t, clientId, id)
	case <-time.After(time.Second):
		t.Fatal("OnClose was not called after client disconnect")
	}
}

func TestWebSocket_RemoveConnectionListener(t *testing.T) {
	wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)
	wm.AddConnectionListener(realtime.Listener{ID: "l1", OnClose: func(string) {}})
	assert.Len(t, wm.connectionListeners, 1)

	wm.RemoveConnectionListener("l1")
	assert.Len(t, wm.connectionListeners, 0)
}

func TestWebSocket_RegisterListener_InvokedOnMessage(t *testing.T) {
	wm, srv := newTestServer(t)
	conn := dialWS(t, srv)
	readMsg(t, conn) // drain CONNECTED

	received := make(chan realtime.Message, 1)
	wm.RegisterListener(realtime.MessageListener{
		Type: "CUSTOM",
		OnMessage: func(msg realtime.Message) {
			received <- msg
		},
	})

	payload, _ := json.Marshal(realtime.Message{Type: "CUSTOM", Message: "hello"})
	require.NoError(t, conn.WriteMessage(gorillaws.TextMessage, payload))

	select {
	case msg := <-received:
		assert.Equal(t, "CUSTOM", msg.Type)
	case <-time.After(time.Second):
		t.Fatal("listener was not invoked")
	}
}

func TestWebSocket_Ping_ReturnsPong(t *testing.T) {
	_, srv := newTestServer(t)
	conn := dialWS(t, srv)
	readMsg(t, conn) // drain CONNECTED

	payload, _ := json.Marshal(realtime.Message{Type: realtime.PING})
	require.NoError(t, conn.WriteMessage(gorillaws.TextMessage, payload))

	msg := readMsg(t, conn)
	assert.Equal(t, realtime.PONG, msg.Type)
}

func TestWebSocket_OnClose_CanCallRemoveConnectionListener(t *testing.T) {
	wm, srv := newTestServer(t)
	conn := dialWS(t, srv)
	clientId := readMsg(t, conn).Message.(string)

	done := make(chan struct{})
	wm.AddConnectionListener(realtime.Listener{
		ID: "self-removing",
		OnClose: func(id string) {
			if id == clientId {
				wm.RemoveConnectionListener("self-removing")
				close(done)
			}
		},
	})

	conn.Close()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("OnClose did not complete (possible deadlock)")
	}
}

func TestWebSocket_Broadcast_ReachesClient(t *testing.T) {
	wm, srv := newTestServer(t)
	conn := dialWS(t, srv)
	readMsg(t, conn) // drain CONNECTED

	err := wm.Broadcast(realtime.Message{Type: realtime.RESOURCE_PATCH, Message: "payload"})
	require.NoError(t, err)

	msg := readMsg(t, conn)
	assert.Equal(t, realtime.RESOURCE_PATCH, msg.Type)
}

func TestWebSocket_CheckOrigin(t *testing.T) {
	tests := []struct {
		name, allowed, origin string
		want                  bool
	}{
		{"no origin header", "", "", true},
		{"same host", "", "http://phi.example", true},
		{"foreign origin", "", "http://evil.example", false},
		{"configured origin", "http://localhost:5173", "http://localhost:5173", true},
		{"foreign origin with one configured", "http://localhost:5173", "http://evil.example", false},
		{"wildcard", "*", "http://evil.example", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://phi.example/ws", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			assert.Equal(t, tt.want, checkOrigin(tt.allowed)(r))
		})
	}
}

func TestWebSocket_BroadcastDuringConnectArrivesAfterInitialState(t *testing.T) {
	wm, srv := newTestServer(t)
	wm.AddConnectionListener(realtime.Listener{
		ID: "sync",
		OnConnect: func(id string) {
			require.NoError(t, wm.Broadcast(realtime.Message{Type: realtime.RESOURCE_PATCH, Message: "newer"}))
			require.NoError(t, wm.SendMessage(realtime.Message{Type: realtime.RESOURCE_SYNC, Message: "older"}, id))
		},
	})

	conn := dialWS(t, srv)

	assert.Equal(t, realtime.CONNECTED, readMsg(t, conn).Type)
	assert.Equal(t, realtime.RESOURCE_SYNC, readMsg(t, conn).Type)
	assert.Equal(t, realtime.RESOURCE_PATCH, readMsg(t, conn).Type)
}

func TestWebSocket_AddConnectionListener_RejectsDisconnectedClient(t *testing.T) {
	wm := NewWebSocketManager(config.Config{}).(*WebSocketManagerImpl)

	assert.False(t, wm.AddConnectionListener(realtime.Listener{ID: "l1", ClientID: "gone"}))
	assert.Empty(t, wm.connectionListeners)
}
