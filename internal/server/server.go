package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/matramdans/relix/web"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Server struct {
	cfg *config.Config
	mgr *whatsapp.Manager
	mux *http.ServeMux
	h   *handler
}

// New returns a server. restart is called after an update was installed.
func New(cfg *config.Config, mgr *whatsapp.Manager, restart func()) *Server {
	s := &Server{cfg: cfg, mgr: mgr, mux: http.NewServeMux()}
	s.routes()
	s.h.restart = restart
	return s
}

func (s *Server) routes() {
	h := &handler{mgr: s.mgr, apiKey: s.cfg.APIKey, allowlist: s.cfg.IPAllowlist}
	s.h = h
	rl := newRateLimiter(s.cfg.RateLimit)

	s.mux.HandleFunc("GET /health", h.health)
	s.mux.HandleFunc("GET /api/health", rl(h.auth(h.serverHealth)))
	s.mux.HandleFunc("GET /api/updates", rl(h.auth(h.getUpdates)))
	s.mux.HandleFunc("PUT /api/updates", rl(h.auth(h.setUpdates)))
	s.mux.HandleFunc("POST /api/updates/check", rl(h.auth(h.checkUpdates)))
	s.mux.HandleFunc("POST /api/updates/install", rl(h.auth(h.installUpdate)))
	s.mux.HandleFunc("GET /metrics", h.auth(promhttp.Handler().ServeHTTP)) // names the linked numbers
	s.mux.HandleFunc("GET /ws", h.authWS(h.wsEvents))
	s.mux.HandleFunc("POST /mcp", h.mcpServe(s.mux))
	s.mux.HandleFunc("GET /openapi.json", h.auth(h.serveOpenAPI))
	s.mux.HandleFunc("GET /docs",         h.auth(h.serveDocs))
	s.mux.Handle("GET /", uiHandler(web.Dist()))

	// dashboard password
	s.mux.HandleFunc("GET /api/auth", rl(h.getAuth))
	s.mux.HandleFunc("POST /api/auth/setup", rl(authForm(h.setupPassword)))
	s.mux.HandleFunc("POST /api/auth/login", rl(authForm(h.login)))
	s.mux.HandleFunc("POST /api/auth/logout", rl(authForm(h.logout)))
	s.mux.HandleFunc("PUT /api/auth/password", rl(authForm(h.changePassword)))

	// AI replies (global-key only)
	s.mux.HandleFunc("GET /api/integrations", rl(h.auth(h.getIntegrations)))
	s.mux.HandleFunc("PUT /api/integrations", rl(h.auth(h.setIntegrations)))
	s.mux.HandleFunc("POST /api/integrations/webhook/preview", rl(h.auth(h.previewWebhook)))
	s.mux.HandleFunc("POST /api/chatwoot/webhook/{token}", h.chatwootWebhook) // no rate limit: agents would lose messages
	s.mux.HandleFunc("GET /api/ai", rl(h.auth(h.getAI)))
	s.mux.HandleFunc("PUT /api/ai", rl(h.auth(h.setAI)))
	s.mux.HandleFunc("DELETE /api/ai", rl(h.auth(h.resetAI)))
	s.mux.HandleFunc("POST /api/ai/test", rl(h.auth(h.testAI)))
	s.mux.HandleFunc("GET /api/ai/skills", rl(h.auth(h.listSkills)))
	s.mux.HandleFunc("POST /api/ai/skills", rl(h.auth(h.saveSkill)))
	s.mux.HandleFunc("PUT /api/ai/skills/{skill}", rl(h.auth(h.saveSkill)))
	s.mux.HandleFunc("DELETE /api/ai/skills/{skill}", rl(h.auth(h.deleteSkill)))
	s.mux.HandleFunc("GET /api/devices/{id}/chats/{jid}/ai", rl(h.auth(h.getChatAI)))
	s.mux.HandleFunc("PUT /api/devices/{id}/chats/{jid}/ai", rl(h.auth(h.setChatAI)))

	// message history
	s.mux.HandleFunc("GET /api/stats", rl(h.auth(h.messageStats)))
	s.mux.HandleFunc("GET /api/link-previews", rl(h.auth(h.getLinkPreviews)))
	s.mux.HandleFunc("PUT /api/link-previews", rl(h.auth(h.setLinkPreviews)))
	s.mux.HandleFunc("GET /api/history", rl(h.auth(h.getHistory)))
	s.mux.HandleFunc("PUT /api/history", rl(h.auth(h.setHistory)))
	s.mux.HandleFunc("GET /api/labels", rl(h.auth(h.listLabels)))
	s.mux.HandleFunc("POST /api/labels", rl(h.auth(h.saveLabel)))
	s.mux.HandleFunc("PUT /api/labels/{label}", rl(h.auth(h.saveLabel)))
	s.mux.HandleFunc("DELETE /api/labels/{label}", rl(h.auth(h.deleteLabel)))
	s.mux.HandleFunc("GET /api/devices/{id}/contacts", rl(h.authDevice(h.listContacts)))
	s.mux.HandleFunc("GET /api/devices/{id}/stickers", rl(h.authDevice(h.listStickers)))
	s.mux.HandleFunc("GET /api/devices/{id}/stickers/{sticker}", h.authDevice(h.getSticker)) // the inbox shows dozens at once, so no rate limit
	s.mux.HandleFunc("GET /api/devices/{id}/chats", rl(h.authDevice(h.listChats)))
	s.mux.HandleFunc("PUT /api/devices/{id}/chats/{jid}", rl(h.authDevice(h.updateChat)))
	s.mux.HandleFunc("DELETE /api/devices/{id}/chats/{jid}", rl(h.authDevice(h.deleteChat)))
	s.mux.HandleFunc("GET /api/devices/{id}/chats/{jid}/messages", rl(h.authDevice(h.listMessages)))
	s.mux.HandleFunc("POST /api/devices/{id}/chats/{jid}/read", rl(h.authDevice(h.markChatRead)))
	s.mux.HandleFunc("POST /api/devices/{id}/chats/{jid}/history", rl(h.authDevice(h.requestHistory)))

	// devices (global-key only — no {id}, or destructive ops)
	s.mux.HandleFunc("GET /api/devices", rl(h.auth(h.listDevices)))
	s.mux.HandleFunc("POST /api/devices/pair", rl(h.auth(h.addDeviceWithPairing)))
	s.mux.HandleFunc("POST /api/devices", rl(h.auth(h.addDevice)))
	s.mux.HandleFunc("DELETE /api/devices/{id}", rl(h.auth(h.removeDevice)))
	s.mux.HandleFunc("PUT /api/devices/{id}/webhook", rl(h.auth(h.setDeviceWebhook))) // decides who gets the messages
	s.mux.HandleFunc("PUT /api/devices/{id}/label", rl(h.authDevice(h.setDeviceLabel)))
	s.mux.HandleFunc("GET /api/devices/{id}/qr", rl(h.authDevice(h.deviceQR)))
	s.mux.HandleFunc("GET /api/devices/{id}/status", rl(h.authDevice(h.deviceStatus)))
	s.mux.HandleFunc("POST /api/devices/{id}/reconnect", rl(h.authDevice(h.reconnectDevice)))
	// send
	s.mux.HandleFunc("POST /api/devices/{id}/send", rl(h.authDevice(h.sendText)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/media",     rl(h.authDevice(h.sendMedia)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/image",     rl(h.authDevice(h.sendImage)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/video",     rl(h.authDevice(h.sendVideo)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/audio",     rl(h.authDevice(h.sendAudio)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/document",  rl(h.authDevice(h.sendDocument)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/sticker",   rl(h.authDevice(h.sendSticker)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/location", rl(h.authDevice(h.sendLocation)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/contact",  rl(h.authDevice(h.sendContact)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/poll",     rl(h.authDevice(h.sendPoll)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/presence", rl(h.authDevice(h.sendPresence)))
	// messages
	s.mux.HandleFunc("POST /api/devices/{id}/message/read",                       rl(h.authDevice(h.markRead)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/revoke",                     rl(h.authDevice(h.revokeMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/react",                      rl(h.authDevice(h.reactMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/edit",                       rl(h.authDevice(h.editMessage)))
	s.mux.HandleFunc("GET /api/devices/{id}/message/{msg_id}/link-image",         rl(h.authDevice(h.linkImage)))
	s.mux.HandleFunc("GET /api/devices/{id}/message/{msg_id}/download",           rl(h.authDevice(h.downloadMedia)))
	s.mux.HandleFunc("GET /api/devices/{id}/message/{msg_id}/info",               rl(h.authDevice(h.messageInfo)))
	// user
	s.mux.HandleFunc("POST /api/devices/{id}/user/check", rl(h.authDevice(h.checkPhones)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/info", rl(h.authDevice(h.getContactInfo)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/block", rl(h.authDevice(h.setUserBlock)))
	s.mux.HandleFunc("POST /api/devices/{id}/user/presence/subscribe", rl(h.authDevice(h.subscribePresence)))
	// groups
	s.mux.HandleFunc("GET /api/devices/{id}/group", rl(h.authDevice(h.getGroupInfo)))
	s.mux.HandleFunc("POST /api/devices/{id}/group", rl(h.authDevice(h.createGroup)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/participants", rl(h.authDevice(h.updateGroupParticipants)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/join", rl(h.authDevice(h.joinGroup)))
	s.mux.HandleFunc("POST /api/devices/{id}/group/leave", rl(h.authDevice(h.leaveGroup)))
	// scheduled messages
	s.mux.HandleFunc("POST /api/devices/{id}/scheduled",   rl(h.authDevice(h.createScheduled)))
	s.mux.HandleFunc("GET /api/devices/{id}/scheduled",    rl(h.authDevice(h.listScheduled)))
	s.mux.HandleFunc("DELETE /api/scheduled/{id}",         rl(h.auth(h.cancelScheduled)))
	// repeating messages
	s.mux.HandleFunc("GET /api/devices/{id}/repeating", rl(h.authDevice(h.listRepeating)))
	s.mux.HandleFunc("POST /api/devices/{id}/repeating", rl(h.authDevice(h.createRepeating)))
	s.mux.HandleFunc("POST /api/devices/{id}/repeating/preview", rl(h.authDevice(h.previewRepeating)))
	s.mux.HandleFunc("GET /api/devices/{id}/repeating/{repeating}", rl(h.authDevice(h.getRepeating)))
	s.mux.HandleFunc("PUT /api/devices/{id}/repeating/{repeating}", rl(h.authDevice(h.updateRepeating)))
	s.mux.HandleFunc("DELETE /api/devices/{id}/repeating/{repeating}", rl(h.authDevice(h.deleteRepeating)))
	s.mux.HandleFunc("GET /api/devices/{id}/repeating/{repeating}/runs", rl(h.authDevice(h.repeatingRuns)))
	s.mux.HandleFunc("POST /api/devices/{id}/repeating/{repeating}/{action}", rl(h.authDevice(h.changeRepeating)))

	// broadcasts
	s.mux.HandleFunc("GET /api/devices/{id}/broadcasts", rl(h.authDevice(h.listBroadcasts)))
	s.mux.HandleFunc("POST /api/devices/{id}/broadcasts", rl(h.authDevice(h.startBroadcast)))
	s.mux.HandleFunc("GET /api/devices/{id}/broadcasts/{broadcast}", rl(h.authDevice(h.getBroadcast)))
	s.mux.HandleFunc("DELETE /api/devices/{id}/broadcasts/{broadcast}", rl(h.authDevice(h.deleteBroadcast)))
	s.mux.HandleFunc("GET /api/devices/{id}/broadcasts/{broadcast}/recipients", rl(h.authDevice(h.broadcastRecipients)))
	s.mux.HandleFunc("GET /api/devices/{id}/broadcasts/{broadcast}/report", rl(h.authDevice(h.broadcastReport)))
	s.mux.HandleFunc("POST /api/devices/{id}/broadcasts/{broadcast}/{action}", rl(h.authDevice(h.changeBroadcast)))

	// blast
	s.mux.HandleFunc("POST /api/devices/{id}/send/blast", rl(h.authDevice(h.sendBlast)))
	// star
	s.mux.HandleFunc("POST /api/devices/{id}/message/star", rl(h.authDevice(h.starMessage)))
	// status / story
	for _, kind := range []string{"text", "image", "video", "audio"} {
		s.mux.HandleFunc("POST /api/devices/{id}/send/status/"+kind, rl(h.authDevice(h.sendStatus(kind))))
	}
	s.mux.HandleFunc("GET /api/devices/{id}/statuses/audience", rl(h.authDevice(h.statusAudience)))
	s.mux.HandleFunc("GET /api/devices/{id}/statuses", rl(h.authDevice(h.listStatuses)))
	s.mux.HandleFunc("DELETE /api/devices/{id}/statuses/{status}", rl(h.authDevice(h.deleteStatus)))
	// newsletters
	s.mux.HandleFunc("GET /api/devices/{id}/newsletter", rl(h.authDevice(h.listNewsletters)))
	s.mux.HandleFunc("GET /api/devices/{id}/newsletter/{jid}", rl(h.authDevice(h.getNewsletter)))
	s.mux.HandleFunc("POST /api/devices/{id}/newsletter/follow", rl(h.authDevice(h.followNewsletter)))
	s.mux.HandleFunc("POST /api/devices/{id}/newsletter/mute", rl(h.authDevice(h.muteNewsletter)))
	// per-device proxy
	s.mux.HandleFunc("GET /api/devices/{id}/proxy", rl(h.authDevice(h.getDeviceProxy)))
	s.mux.HandleFunc("PUT /api/devices/{id}/proxy", rl(h.authDevice(h.setDeviceProxy)))
	// per-device API keys (global key required to manage)
	s.mux.HandleFunc("POST /api/devices/{id}/keys",   rl(h.auth(h.createDeviceKey)))
	s.mux.HandleFunc("GET /api/devices/{id}/keys",    rl(h.auth(h.listDeviceKeys)))
	s.mux.HandleFunc("DELETE /api/keys/{key}",        rl(h.auth(h.revokeDeviceKey)))
	// message actions
	s.mux.HandleFunc("POST /api/devices/{id}/send/mention",  rl(h.authDevice(h.sendMention)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/forward",  rl(h.authDevice(h.forwardMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/message/pin",   rl(h.authDevice(h.pinMessage)))
	s.mux.HandleFunc("POST /api/devices/{id}/send/buttons",  rl(h.authDevice(h.sendButtons)))
	// message queue
	s.mux.HandleFunc("POST /api/devices/{id}/queue",  rl(h.authDevice(h.enqueueMessage)))
	s.mux.HandleFunc("GET /api/devices/{id}/queue",   rl(h.authDevice(h.listQueued)))
	s.mux.HandleFunc("DELETE /api/queue/{id}",        rl(h.auth(h.cancelQueued)))
	// profile & settings
	s.mux.HandleFunc("GET /api/devices/{id}/user/avatar",    rl(h.authDevice(h.getProfilePicture)))
	s.mux.HandleFunc("PUT /api/devices/{id}/user/avatar",    rl(h.authDevice(h.setProfilePhoto)))
	s.mux.HandleFunc("PUT /api/devices/{id}/user/about",     rl(h.authDevice(h.setAbout)))
	s.mux.HandleFunc("GET /api/devices/{id}/user/blocklist", rl(h.authDevice(h.getBlocklist)))
	s.mux.HandleFunc("GET /api/devices/{id}/user/privacy",   rl(h.authDevice(h.getPrivacySettings)))
	s.mux.HandleFunc("PUT /api/devices/{id}/user/privacy",   rl(h.authDevice(h.setPrivacySettings)))
	// group settings
	s.mux.HandleFunc("GET /api/devices/{id}/group/list",        rl(h.authDevice(h.listJoinedGroups)))
	s.mux.HandleFunc("PUT /api/devices/{id}/group/name",        rl(h.authDevice(h.setGroupName)))
	s.mux.HandleFunc("PUT /api/devices/{id}/group/description", rl(h.authDevice(h.setGroupDescription)))
	s.mux.HandleFunc("PUT /api/devices/{id}/group/icon",        rl(h.authDevice(h.setGroupIcon)))
	s.mux.HandleFunc("PUT /api/devices/{id}/group/settings",    rl(h.authDevice(h.setGroupSettings)))
	s.mux.HandleFunc("GET /api/devices/{id}/group/invite-link", rl(h.authDevice(h.getGroupInviteLink)))
}

func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	// Wrap the entire mux with CORS + optional IP allowlist.
	var root http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key, Authorization, MCP-Protocol-Version, Mcp-Method, Mcp-Name")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
	if len(s.h.allowlist) > 0 {
		h := s.h
		inner := root
		root = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ipAllowlist(inner.ServeHTTP)(w, r)
		})
	}

	srv := &http.Server{Handler: root}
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
