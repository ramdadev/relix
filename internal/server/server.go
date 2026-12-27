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
	mgr *whatsapp.Manager
	mux *http.ServeMux
}

func New(cfg *config.Config, mgr *whatsapp.Manager) *Server {
	s := &Server{cfg: cfg, mgr: mgr, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	h := &handler{mgr: s.mgr, apiKey: s.cfg.APIKey}
	rl := newRateLimiter(s.cfg.RateLimit)

	s.mux.HandleFunc("GET /health", h.health)

	s.mux.HandleFunc("GET /api/devices", rl(h.auth(h.listDevices)))
	s.mux.HandleFunc("POST /api/devices", rl(h.auth(h.addDevice)))
	s.mux.HandleFunc("DELETE /api/devices/{id}", rl(h.auth(h.removeDevice)))
	s.mux.HandleFunc("GET /api/devices/{id}/qr", rl(h.auth(h.deviceQR)))
	s.mux.HandleFunc("GET /api/devices/{id}/status", rl(h.auth(h.deviceStatus)))
	s.mux.HandleFunc("POST /api/devices/{id}/send", rl(h.auth(h.sendText)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/media", rl(h.auth(h.sendMedia)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/sticker", rl(h.auth(h.sendSticker)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/location", rl(h.auth(h.sendLocation)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/contact", rl(h.auth(h.sendContact)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/poll", rl(h.auth(h.sendPoll)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/presence", rl(h.auth(h.sendPresence)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/read", rl(h.auth(h.markRead)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/revoke", rl(h.auth(h.revokeMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/react", rl(h.auth(h.reactMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/edit", rl(h.auth(h.editMessage)))
	s.mux.HandleFunc("GET /api/devices/{id}/message/{msg_id}/download", rl(h.auth(h.downloadMedia)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/check", rl(h.auth(h.checkPhones)))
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
