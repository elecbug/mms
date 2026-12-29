package transport

import (
	"context"
	"net/http"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func (s *Server) chatBlocks(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.accounts.Session(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	list, err := s.games.Blocks(ctx, session)
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, map[string][]game.ChatBlock{"blocks": list})
}

func (s *Server) moderateChat(w http.ResponseWriter, r *http.Request) {
	var in game.ChatRequest
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	session, err := s.accounts.Session(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	action := r.PathValue("action")
	if action != "report" && action != "block" && action != "unblock" {
		http.NotFound(w, r)
		return
	}
	limit := 30
	if action == "report" {
		limit = 6
	}
	if err := s.accounts.Limit(ctx, "chat:"+action+":"+session.ID, limit, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	if err := s.games.ModerateChat(ctx, session, action, in); err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	reports, err := s.accounts.Reports(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	if reports == nil {
		reports = []account.ChatReport{}
	}
	jsonResponse(w, 200, map[string][]account.ChatReport{"reports": reports})
}

func (s *Server) reviewReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID             string `json:"id"`
		MuteMinutes    *int   `json:"muteMinutes"`
		SuspendMinutes *int   `json:"suspendMinutes"`
		Permanent      bool   `json:"permanent"`
		ActionReason   string `json:"actionReason"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	if in.MuteMinutes == nil || in.SuspendMinutes == nil {
		apiError(w, account.ErrReportInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	report, err := s.accounts.ReviewReport(ctx, s.cookie(r, "session"), in.ID, account.ReportAction{
		MuteMinutes: *in.MuteMinutes, SuspendMinutes: *in.SuspendMinutes,
		Permanent: in.Permanent, Reason: in.ActionReason,
	})
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]account.ChatReport{"report": report})
}

func (s *Server) deleteReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := s.accounts.DeleteReport(ctx, s.cookie(r, "session"), in.ID); err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) activeRestrictions(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	rows, err := s.accounts.ActiveRestrictions(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string][]account.ActiveRestriction{"restrictions": rows})
}

func (s *Server) liftRestrictions(w http.ResponseWriter, r *http.Request) {
	var in account.LiftRequest
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := s.accounts.LiftRestrictions(ctx, s.cookie(r, "session"), in); err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}
