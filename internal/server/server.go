package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/fulfillment/internal/model"
	"example.com/fulfillment/internal/service"
	"example.com/fulfillment/internal/store"
)

// Server exposes the service over HTTP on the configured port.
type Server struct {
	svc    *service.Service
	server *http.Server
}

// New builds a server bound to the given port.
func New(svc *service.Service, port int) *Server {
	mux := http.NewServeMux()
	s := &Server{svc: svc}
	s.register(mux)
	s.server = &http.Server{
		Addr:    ":" + strconv.Itoa(port),
		Handler: mux,
	}
	return s
}

func (s *Server) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("POST /orders", s.createOrder)
	mux.HandleFunc("GET /orders", s.listOrders)
	mux.HandleFunc("GET /orders/{id}", s.getOrder)
	mux.HandleFunc("POST /orders/{id}/pay", s.payOrder)
	mux.HandleFunc("POST /orders/{id}/advance", s.advanceOrder)
}

// Start begins listening for HTTP requests.
func (s *Server) Start() error {
	return s.server.ListenAndServe()
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var o model.Order
	if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.svc.CreateOrder(&o); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, o)
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.List())
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.svc.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) payOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.svc.Pay(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusPaymentRequired, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) advanceOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.svc.Advance(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
