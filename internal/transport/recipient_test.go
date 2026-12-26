package transport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func TestAdminRecipientLookup(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Admin", "1234567890", nil)
	_, member := signup(t, plain, "Player", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", `{"name":"Visitor"}`, nil, 200)
	id := func(cookie *http.Cookie) string {
		t.Helper()
		session, err := s.accounts.Session(t.Context(), cookie.Value)
		if err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	opts := s.options
	opts.Account.AdminID = id(admin)
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	server := httptest.NewServer(configured)
	defer server.Close()

	const check = "/api/auth/recipient"
	const nickname = `{"name":" PLAYER "}`
	request(t, plain, check, nickname, admin, 403)
	request(t, server, check, nickname, nil, 401)
	for _, cookie := range []*http.Cookie{member, guest} {
		request(t, server, check, nickname, cookie, 403)
		request(t, server, check, `{"name":"Missing"}`, cookie, 403)
	}
	for _, name := range []string{"", "?", "bad/name", strings.Repeat("a", 129)} {
		request(t, server, check, fmt.Sprintf(`{"name":%q}`, name), admin, 400)
	}
	for _, name := range []string{"admin", id(admin)} {
		request(t, server, check, fmt.Sprintf(`{"name":%q}`, name), admin, 400)
		request(t, server, "/api/auth/message", fmt.Sprintf(`{"name":%q,"text":"Hi"}`, name), admin, 400)
	}
	for _, name := range []string{"Visitor", id(guest), member.Value} {
		request(t, server, check, fmt.Sprintf(`{"name":%q}`, name), admin, 404)
	}

	target := id(member)
	byID := fmt.Sprintf(`{"name":%q}`, target)
	for _, body := range []string{nickname, byID} {
		b, _ := request(t, server, check, body, admin, 200)
		if strings.TrimSpace(string(b)) != `{"ok":true}` {
			t.Fatalf("recipient check disclosed account data: %s", b)
		}
	}
	gift := fmt.Sprintf(`{"name":%q,"item":"neck:bell"}`, target)
	message := fmt.Sprintf(`{"name":%q,"text":"Hello"}`, target)
	request(t, server, "/api/auth/gift", gift, admin, 200)
	request(t, server, "/api/auth/message", message, admin, 200)
	b, _ := request(t, server, "/api/inbox", "", member, 200)
	var box account.Inbox
	if err := json.Unmarshal(b, &box); err != nil || len(box.Entries) != 2 ||
		box.Entries[0].Text != "Hello" || box.Entries[1].Item != "neck:bell" {
		t.Fatalf("expected only the two actual deliveries: %s", b)
	}

	// A successful lookup is only advisory. Deletion must block both sends.
	request(t, server, "/api/auth/delete", `{"password":"1234567890"}`, member, 200)
	request(t, server, check, nickname, admin, 404)
	request(t, server, check, byID, admin, 404)
	request(t, server, "/api/auth/gift", gift, admin, 404)
	request(t, server, "/api/auth/message", message, admin, 404)
}
