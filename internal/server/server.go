package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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
	s.mux.Handle("GET /metrics", promhttp.Handler())
	s.mux.HandleFunc("GET /ws", h.auth(h.wsEvents))
	s.mux.HandleFunc("POST /mcp", h.auth(h.mcpServe))

	// devices
	s.mux.HandleFunc("GET /api/devices", rl(h.auth(h.listDevices)))
	s.mux.HandleFunc("POST /api/devices/pair", rl(h.auth(h.addDeviceWithPairing)))
	s.mux.HandleFunc("POST /api/devices", rl(h.auth(h.addDevice)))
	s.mux.HandleFunc("DELETE /api/devices/{id}", rl(h.auth(h.removeDevice)))
	s.mux.HandleFunc("GET /api/devices/{id}/qr", rl(h.auth(h.deviceQR)))
	s.mux.HandleFunc("GET /api/devices/{id}/status", rl(h.auth(h.deviceStatus)))
	s.mux.HandleFunc("POST /api/devices/{id}/reconnect", rl(h.auth(h.reconnectDevice)))
	// send
	s.mux.HandleFunc("POST /api/devices/{id}/send", rl(h.auth(h.sendText)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/media", rl(h.auth(h.sendMedia)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/sticker",  rl(h.auth(h.sendSticker)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/location", rl(h.auth(h.sendLocation)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/contact",  rl(h.auth(h.sendContact)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/poll",     rl(h.auth(h.sendPoll)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/presence", rl(h.auth(h.sendPresence)))
	// messages
	s.mux.HandleFunc("POST /api/devices/{id}/message/read",                       rl(h.auth(h.markRead)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/revoke",                     rl(h.auth(h.revokeMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/react",                      rl(h.auth(h.reactMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/edit",                       rl(h.auth(h.editMessage)))
	s.mux.HandleFunc("GET /api/devices/{id}/message/{msg_id}/download",           rl(h.auth(h.downloadMedia)))
	// user
	s.mux.HandleFunc("POST /api/devices/{id}/user/check", rl(h.auth(h.checkPhones)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/info", rl(h.auth(h.getContactInfo)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/block", rl(h.auth(h.setUserBlock)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/presence/subscribe", rl(h.auth(h.subscribePresence)))
	// groups
	s.mux.HandleFunc("GET /api/devices/{id}/group", rl(h.auth(h.getGroupInfo)))
	s.mux.HandleFunc("POST /api/devices/{id}/group", rl(h.auth(h.createGroup)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/participants", rl(h.auth(h.updateGroupParticipants)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/join", rl(h.auth(h.joinGroup)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/leave", rl(h.auth(h.leaveGroup)))
	// scheduled messages
	s.mux.HandleFunc("POST /api/devices/{id}/scheduled",   rl(h.auth(h.createScheduled)))
	s.mux.HandleFunc("GET /api/devices/{id}/scheduled",    rl(h.auth(h.listScheduled)))
	s.mux.HandleFunc("DELETE /api/scheduled/{id}",         rl(h.auth(h.cancelScheduled)))
	// blast
	s.mux.HandleFunc("POST /api/devices/{id}/send/blast", rl(h.auth(h.sendBlast)))
	// star
	s.mux.HandleFunc("POST /api/devices/{id}/message/star", rl(h.auth(h.starMessage)))
	// status / story
	s.mux.HandleFunc("POST /api/devices/{id}/send/status/text",  rl(h.auth(h.sendStatusText)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/status/image", rl(h.auth(h.sendStatusImage)))
	// newsletters
	s.mux.HandleFunc("GET /api/devices/{id}/newsletter", rl(h.auth(h.listNewsletters)))
	s.mux.HandleFunc("GET /api/devices/{id}/newsletter/{jid}", rl(h.auth(h.getNewsletter)))
	s.mux.HandleFunc("POST /api/devices/{id}/newsletter/follow", rl(h.auth(h.followNewsletter)))
	s.mux.HandleFunc("POST /api/devices/{id}/newsletter/mute", rl(h.auth(h.muteNewsletter)))
	// per-device proxy
	s.mux.HandleFunc("GET /api/devices/{id}/proxy", rl(h.auth(h.getDeviceProxy)))
	s.mux.HandleFunc("PUT /api/devices/{id}/proxy", rl(h.auth(h.setDeviceProxy)))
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
