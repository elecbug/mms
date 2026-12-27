package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func TestCoinGiftEndpoint(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Alice", "1234567890", nil)
	_, member := signup(t, plain, "Bob", "1234567890", nil)
	_, other := signup(t, plain, "Carol", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", `{"name":"Alice"}`, nil, 200)
	sender, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := s.options
	opts.Account.AdminID = sender.ID
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	server := httptest.NewServer(configured)
	defer server.Close()

	const path = "/api/auth/gift-coins"
	const gift = `{"name":"Bob","amount":25,"requestId":"first-test-request"}`
	request(t, plain, path, gift, admin, 403)
	request(t, server, path, gift, nil, 401)
	for _, caller := range []*http.Cookie{guest, member} {
		request(t, server, path, gift, caller, 403)
	}
	for _, bad := range []string{
		`{"name":"Bob","amount":1}`,
		`{"name":"Bob","amount":1,"requestId":"short"}`,
		`{"name":"Bob","amount":1,"requestId":"first-test-request","admin":true}`,
		`{"name":"Bob","amount":0,"requestId":"first-test-request"}`,
		`{"name":"Bob","amount":-1,"requestId":"first-test-request"}`,
		`{"name":"Bob","amount":1.5,"requestId":"first-test-request"}`,
		`{"name":"Bob","amount":100001,"requestId":"first-test-request"}`,
		`{"name":"alice","amount":5,"requestId":"first-test-request"}`,
	} {
		request(t, server, path, bad, admin, 400)
	}
	request(t, server, path, `{"name":"Missing","amount":25,"requestId":"first-test-request"}`, admin, 404)
	request(t, server, path, gift, admin, 200)
	request(t, server, path, gift, admin, 200)
	request(t, server, path, `{"name":"Carol","amount":25,"requestId":"first-test-request"}`, admin, 409)
	request(t, server, path, `{"name":"Bob","amount":25,"requestId":"second-test-request"}`, admin, 200)
	for user, want := range map[*http.Cookie]int{member: 150, other: 100, admin: -1} {
		body, _ := request(t, server, "/api/profile", "", user, 200)
		var stats account.Stats
		if err := json.Unmarshal(body, &stats); err != nil || stats.Coins == nil || *stats.Coins != want {
			t.Fatalf("expected %d coins, got %s: %v", want, body, err)
		}
	}
	body, _ := request(t, server, "/api/inbox", "", member, 200)
	var inbox account.Inbox
	if err := json.Unmarshal(body, &inbox); err != nil || len(inbox.Entries) != 2 || inbox.Entries[0].Coins != 25 {
		t.Fatalf("wrong coin gift history: %s, %v", body, err)
	}
}
