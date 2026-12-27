package transport

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) giftCoins(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string `json:"name"`
		Amount    int    `json:"amount"`
		RequestID string `json:"requestId"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.accounts.Limit(ctx, "auth:"+s.remoteIP(r), 60, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	if err := s.accounts.SendCoins(ctx, s.cookie(r, "session"), in.Name, in.Amount, in.RequestID); err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}
