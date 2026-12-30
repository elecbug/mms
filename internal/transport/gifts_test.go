package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func TestAdminGifts(t *testing.T) {
	s, plain := testServer(t, game.DefaultConfig())
	_, admin := signup(t, plain, "Alice", "1234567890", nil)
	_, member := signup(t, plain, "Bob", "1234567890", nil)
	_, guest := request(t, plain, "/api/auth/guest", `{"name":"Alice"}`, nil, 200)

	type profile struct {
		account.Stats
		AccountID string
		Admin     bool
	}
	get := func(server *httptest.Server, cookie *http.Cookie) profile {
		t.Helper()
		b, _ := request(t, server, "/api/profile", "", cookie, 200)
		var p profile
		if err := json.Unmarshal(b, &p); err != nil || p.AccountID == "" {
			t.Fatalf("missing private profile: %s", b)
		}
		return p
	}
	alice := get(plain, admin)
	if alice.Admin {
		t.Fatal("admin enabled without configuration")
	}
	// Both revisions share storage and session cookies. Only one grants admin rights.
	opts := s.options
	opts.Account.AdminID = alice.AccountID
	configured := New(s.db, opts)
	defer configured.Shutdown(t.Context())
	server := httptest.NewServer(configured)
	defer server.Close()

	const gift, avatar = "/api/auth/gift", "/api/auth/avatar"
	// The robot cat is a seat identity, never a wearable or a gift.
	for _, user := range []*http.Cookie{guest, member, admin} {
		request(t, server, avatar, `{"avatar":{"bot":true}}`, user, 400)
		request(t, server, avatar, `{"avatar":{"fur":"robot"}}`, user, 400)
		request(t, server, avatar, `{"wardrobe":[{"fur":"robot"}]}`, user, 400)
	}
	request(t, server, gift, `{"name":"Bob","item":"fur:robot"}`, admin, 400)
	request(t, server, avatar, `{"avatar":{"decoration":"robot"}}`, admin, 200)

	const trophy = `{"name":" bob ","item":"head:trophy"}`
	const outfit = `{"avatar":{"head":"trophy"},"wardrobe":[{"head":"trophy"}]}`
	request(t, server, gift, trophy, nil, 401)
	for _, user := range []*http.Cookie{guest, member} {
		request(t, server, gift, trophy, user, 403)
		request(t, server, avatar, outfit, user, 403)
	}
	for _, bad := range []string{
		`{`, `{"name":"Bob","item":"head:trophy","admin":true}`,
		`{"name":"?","item":"head:trophy"}`, `{"name":"Bob","item":"head:unknown"}`,
		`{"name":"Bob","item":"quick10"}`, `{"name":"ALICE","item":"head:trophy"}`,
	} {
		request(t, server, gift, bad, admin, 400)
	}
	request(t, server, gift, `{"name":"Missing","item":"head:trophy"}`, admin, 404)
	request(t, server, avatar, `{"avatar":{"head":"unknown"}}`, admin, 400)
	request(t, server, avatar, outfit, admin, 200)
	_, admin = request(t, server, "/api/auth/login", `{"name":"alice","password":"1234567890"}`, admin, 200)

	checkRole := func(server *httptest.Server, enabled bool, head string) {
		t.Helper()
		p := get(server, admin)
		if p.AccountID != alice.AccountID || p.Admin != enabled || len(p.Inventory) != 0 ||
			len(p.Wardrobe) != 1 || p.Wardrobe[0] == nil || p.Wardrobe[0].Head != head {
			t.Fatalf("wrong admin access or stored wardrobe: %+v", p)
		}
		b, _ := request(t, server, "/api/auth/session", "", admin, 200)
		var session struct{ User publicUser }
		if err := json.Unmarshal(b, &session); err != nil || session.User.Avatar.Head != head || strings.Contains(string(b), p.AccountID) {
			t.Fatalf("wrong equipment or leaked account ID: %s", b)
		}
	}
	checkRole(server, true, "trophy")
	checkRole(plain, false, "")
	request(t, plain, gift, trophy, admin, 403)
	request(t, plain, avatar, outfit, admin, 403)

	id := get(server, member).AccountID
	if err := s.db.Run(t.Context(), func(tx storage.Tx) error {
		return account.Record(tx, map[string]account.Match{id: {RoomType: "quick", Outcome: "win", Score: 42}})
	}); err != nil {
		t.Fatal(err)
	}
	request(t, server, avatar, `{"wardrobe":[{"fur":"tabby"}]}`, member, 200)
	before := get(server, member)
	if before.Admin || len(before.Inventory) != 0 {
		t.Fatal("unexpected admin access or grants before gifting")
	}
	for _, body := range []string{`{"name":"Bob","item":"left:fish"}`, trophy} {
		request(t, server, gift, body, admin, 200)
		request(t, server, gift, body, admin, 409)
	}
	after := get(plain, member)
	if len(after.Inventory) != 2 || after.Inventory["left:fish"].Gift != "left:fish" || after.Inventory["quick10"].Gift != "head:trophy" {
		t.Fatalf("wrong gifts: %+v", after.Inventory)
	}
	after.Inventory = nil
	if !reflect.DeepEqual(before, after) {
		t.Fatal("gifts changed stats, streaks, wardrobe or recipient identity")
	}
	request(t, plain, avatar, outfit, member, 200)
	request(t, server, gift, `{"name":"Bob","item":"decoration:admin"}`, admin, 400)
	request(t, server, avatar, `{"avatar":{"decoration":"admin"}}`, member, 403)
	adjustScore := func(score float64) {
		t.Helper()
		if err := s.db.Run(t.Context(), func(tx storage.Tx) error {
			return account.Record(tx, map[string]account.Match{id: {RoomType: "quick", Score: score}})
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, wing := range []string{"robot", "demon", "angel", "early"} {
		key := "decoration:" + wing
		body := `{"name":"Bob","item":"` + key + `"}`
		wear := `{"avatar":{"decoration":"` + wing + `"}}`
		request(t, server, avatar, wear, member, 403)
		if wing == "robot" {
			// A temporary score unlock must not prevent a permanent gift.
			adjustScore(100000)
			request(t, server, avatar, wear, member, 200)
		}
		request(t, server, gift, body, admin, 200)
		if wing == "robot" {
			adjustScore(-100000)
		}
		request(t, server, gift, body, admin, 409)
		request(t, server, avatar, wear, member, 200)
		if item := get(server, member).Inventory[key]; item.Gift != key || item.ExpiresAt != 0 {
			t.Fatalf("missing permanent gift %s: %+v", key, item)
		}
	}
	// Older clients can still send the same gift. Only the effect slot is
	// accepted for new outfits, and back items stay independently wearable.
	const combined = `{"avatar":{"decoration":"robot","effect":"cosmos"},"wardrobe":[{"decoration":"early","effect":"cosmos"}]}`
	request(t, server, avatar, combined, member, 403)
	request(t, server, avatar, `{"avatar":{"effect":"cosmos"}}`, guest, 403)
	request(t, server, avatar, `{"avatar":{"decoration":"cosmos"}}`, admin, 400)
	request(t, server, gift, `{"name":"Bob","item":"decoration:cosmos"}`, admin, 200)
	request(t, server, gift, `{"name":"Bob","item":"effect:cosmos"}`, admin, 409)
	request(t, server, avatar, combined, member, 200)
	p := get(server, member)
	if p.Inventory["cosmos"].Gift != "effect:cosmos" || len(p.Wardrobe) != 1 ||
		p.Wardrobe[0] == nil || *p.Wardrobe[0] != (account.Avatar{Decoration: "early", Effect: "cosmos"}) {
		t.Fatal("wrong Cosmos grant or outfit", p.Inventory, p.Wardrobe)
	}
	session, err := s.accounts.Session(t.Context(), member.Value)
	if err != nil || session.Avatar != (account.Avatar{Decoration: "robot", Effect: "cosmos"}) {
		t.Fatal("Cosmos displaced back item", session.Avatar, err)
	}
}
