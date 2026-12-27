package transport

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) buyItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Item          string `json:"item"`
		ExpectedPrice *int   `json:"expectedPrice"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err != nil {
		apiError(w, err)
		return
	}
	if err := s.accounts.Limit(ctx, "buy:"+session.ID, 30, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	purchase, err := s.accounts.BuyItem(ctx, session, in.Item, in.ExpectedPrice)
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, purchase)
}
