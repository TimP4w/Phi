package realtime

import "net/http"

type RealtimeService interface {
	Upgrade(w http.ResponseWriter, r *http.Request) (string, error)
	Broadcast(message Message) error
	SendMessage(message Message, clientId string) error
	RemoveClientById(clientId string)
	// AddConnectionListener reports false, without registering, when the listener
	// belongs to a client that has already disconnected.
	AddConnectionListener(listener Listener) bool
	RemoveConnectionListener(ID string)
	RegisterListener(listener MessageListener)
}
