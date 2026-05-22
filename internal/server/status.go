package server

import (
	"encoding/json"
	"net/http"
)

type brokerStatusResponse struct {
	QueueDepth       int    `json:"queue_depth"`
	MaxDepth         int    `json:"max_depth"`
	InFlightClient   string `json:"in_flight_client"`
	ConnectedClients int32  `json:"connected_clients"`
}

// HandleBrokerStatus returns current queue state. Does not require auth.
func (s *Server) HandleBrokerStatus(w http.ResponseWriter, r *http.Request) {
	snap := s.queue.Snapshot()
	resp := brokerStatusResponse{
		QueueDepth:       snap.Depth,
		MaxDepth:         snap.MaxDepth,
		InFlightClient:   snap.InFlightClient,
		ConnectedClients: s.connectedClients.Load(),
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Ollama-Broker", "true")
	json.NewEncoder(w).Encode(resp)
}
