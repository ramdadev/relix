package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
)

type Server struct {
	cfg *config.Config
	wa  *whatsapp.Client
	mux *http.ServeMux
}

func New(cfg *config.Config, wa *whatsapp.Client) *Server {
	s := &Server{cfg: cfg, wa: wa, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	h := &handler{wa: s.wa, apiKey: s.cfg.APIKey}

	s.mux.HandleFunc("GET /health", h.health)
	s.mux.HandleFunc("GET /api/status", h.auth(h.status))
	s.mux.HandleFunc("GET /api/qr", h.auth(h.qr))
	s.mux.HandleFunc("POST /api/send", h.auth(h.send))
}

func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{Handler: s.mux}

	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()

	slog.Info("relix listening", "addr", addr)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
