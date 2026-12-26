package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

func TestPrivateInboxAndLiveDelivery(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Sender", "1234567890", nil)
	_, member := signup(t, plain, "Player", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", `{"name":"Player"}`, nil, 200)
	session, err := s.accounts.Session(t.Context(), admin.Value)
	if err != nil {
		t.Fatal(err)
	}
	opts := s.options
	opts.Account.AdminID = session.ID
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	server := httptest.NewServer(configured)
	defer server.Close()

	const message = "/api/auth/message"
	const body = `{"name":" player ","text":"  Hi!\r\n<cat>  "}`
	request(t, plain, message, body, admin, 403)
	request(t, server, message, body, nil, 401)
	for _, cookie := range []*http.Cookie{member, guest} {
		request(t, server, message, body, cookie, 403)
	}
	request(t, server, message, `{"name":"Sender","text":"no"}`, admin, 400)
	request(t, server, message, `{"name":"Unknown","text":"no"}`, admin, 404)
	request(t, server, message, `{"name":"Player","text":" "}`, admin, 400)
	request(t, server, message, `{"name":"Player","text":"hi","admin":true}`, admin, 400)
	request(t, server, "/api/inbox", "", guest, 401)
	request(t, server, "/api/inbox/events", "", guest, 401)
	request(t, server, "/api/inbox/claim", "{}", guest, 401)
	request(t, server, "/api/inbox/read", `{"id":1,"name":"Player"}`, admin, 400)

	// Subscribe on a different instance, then send while connected.
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", plain.URL+"/api/inbox/events", nil)
	req.AddCookie(member)
	req.Header.Set(sessionHeader, sessionMarker(admin.Value))
	res, err := plain.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 409 {
		t.Fatal("allowed a stale session marker")
	}
	req.Header.Set(sessionHeader, sessionMarker(member.Value))
	res, err = plain.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	stream := json.NewDecoder(res.Body)
	stream.DisallowUnknownFields()
	check := func(latest int64, unread int, pending bool) {
		t.Helper()
		var status account.InboxStatus
		if err := stream.Decode(&status); err != nil || status.Latest != latest || status.Unread != unread || status.Pending != pending {
			t.Fatalf("unexpected inbox stream: %+v, %v", status, err)
		}
	}
	check(0, 0, false)
	request(t, server, message, body, admin, 200)
	check(1, 1, true)
	claim, _ := request(t, server, "/api/inbox/claim", "{}", member, 200)
	var n account.Notice
	if err := json.Unmarshal(claim, &n); err != nil || n.Entry == nil || n.Entry.Text != "Hi!\n<cat>" || n.Token == "" {
		t.Fatalf("wrong message: %s", claim)
	}
	adminBox, _ := request(t, server, "/api/inbox", "", admin, 200)
	if !strings.Contains(string(adminBox), `"entries":[]`) || !strings.Contains(string(adminBox), `"admin":true`) {
		t.Fatalf("admin should only see their own inbox: %s", adminBox)
	}
	box, _ := request(t, server, "/api/inbox", "", member, 200)
	if strings.Contains(string(box), n.Token) || !strings.Contains(string(box), `"admin":false`) {
		t.Fatalf("inbox leaked claim or role: %s", box)
	}
	ack := fmt.Sprintf(`{"id":1,"token":%q}`, n.Token)
	request(t, server, "/api/inbox/ack", ack, admin, 409)
	request(t, server, "/api/inbox/ack", ack, member, 200)
	check(1, 1, false)
	request(t, server, "/api/auth/gift", `{"name":"Player","item":"decoration:early"}`, admin, 200)
	check(2, 2, true)
	request(t, server, "/api/inbox/read", `{"id":3}`, member, 409)
	request(t, server, "/api/inbox/read", `{"id":1}`, member, 200)
	check(2, 1, true)
	request(t, server, "/api/auth/logout", "{}", member, 200)
	if err := stream.Decode(&account.InboxStatus{}); err != io.EOF {
		t.Fatalf("notification stream did not close on revocation: %v", err)
	}
}
