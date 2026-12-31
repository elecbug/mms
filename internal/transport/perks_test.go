package transport

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func TestPrivatePerkNotices(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	_, member := signup(t, server, "Sky", "test-password", nil)
	_, other := signup(t, server, "Rain", "test-password", nil)
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	const summary = "/api/profile?view=perks"
	request(t, server, summary, "", nil, 401)
	request(t, server, summary, "", guest, 401)
	owner, err := s.accounts.Session(t.Context(), member.Value)
	if err != nil {
		t.Fatal(err)
	}
	win := account.Match{RoomType: "quick", GameMode: "hardcore", Level: "mega", Capacity: 4, Outcome: "win",
		AllRivalsMined: true, NoBoardActions: true, Score: 100_000, At: 123}
	if err := s.db.Run(t.Context(), func(tx storage.Tx) error {
		return account.Record(tx, map[string]account.Match{owner.ID: win})
	}); err != nil {
		t.Fatal(err)
	}
	check := func(cookie *http.Cookie, want map[string]int64) {
		t.Helper()
		data, _ := request(t, server, "/api/profile", "", cookie, 200)
		var profile struct {
			account.Stats
			PerkConditions map[string]map[string]string `json:"perkConditions"`
		}
		if err := json.Unmarshal(data, &profile); err != nil {
			t.Fatal(err)
		}
		if profile.HighestWing != 0 || profile.QuickBoards != nil || !maps.Equal(profile.PendingPerks, want) || profile.Achievements == nil {
			t.Fatal("wrong lobby notices", profile.PendingPerks)
		}
		small, _ := request(t, server, summary, "", cookie, 200)
		var lobby perkSummary
		decoder := json.NewDecoder(bytes.NewReader(small))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&lobby); err != nil || len(small) >= len(data) {
			t.Fatal("expected a smaller, achievement-only response", err)
		}
		expected := perkSummary{Achievements: profile.Achievements, PendingPerks: profile.PendingPerks}
		if len(want) > 0 {
			expected.PerkConditions = profile.PerkConditions
		}
		if !reflect.DeepEqual(lobby, expected) {
			t.Fatal("lobby and profile disagree on claims, badges or card conditions")
		}
		if cookie != member {
			if len(profile.PerkConditions) != 0 || len(profile.Achievements) != 0 {
				t.Fatal("unearned conditions leaked")
			}
			return
		}
		if len(profile.PerkConditions) != 2 || len(profile.Achievements) != 3 || len(profile.Inventory) != 0 || *profile.Coins != 10 {
			t.Fatal("missing or unearned conditions", profile.PerkConditions)
		}
		for _, id := range []string{"ghost", "superghost"} {
			if profile.Achievements[id] != (account.Achievement{EarnedAt: win.At, Coins: 5}) || profile.PerkConditions[id]["ko"] == "" || profile.PerkConditions[id]["en"] == "" {
				t.Fatal("missing achievement or condition", id)
			}
		}
	}
	all := map[string]int64{"ghost": 123, "superghost": 123, "decoration:robot": 123}
	check(member, all)
	check(other, nil)
	const ack = "/api/perks/ack"
	const partial = `{"pendingPerks":{"ghost":123,"superghost":124,"dollar":123}}`
	request(t, server, ack, partial, nil, 401)
	request(t, server, ack, partial, guest, 401)
	request(t, server, ack, partial, other, 200)
	request(t, server, ack, `{"pendingPerks":{"ghost":0}}`, member, 400)
	request(t, server, ack, `{"pendingPerks":{"ghost":123},"accountId":"other"}`, member, 400)
	check(member, all)
	for range 2 {
		request(t, server, ack, partial, member, 200)
		check(member, map[string]int64{"superghost": 123, "decoration:robot": 123})
	}
	request(t, server, ack, `{"pendingPerks":{"superghost":123,"decoration:robot":123}}`, member, 200)
	check(member, nil)

	const claim = "/api/perks/claim"
	const body = `{"id":"ghost"}`
	request(t, server, claim, body, nil, 401)
	request(t, server, claim, body, guest, 401)
	request(t, server, claim, body, other, 403)
	for _, invalid := range []string{`{}`, `{"id":"decoration:admin"}`, `{"id":"decoration:early"}`, `{"id":"head:orbit"}`,
		`{"id":"ghost","coins":1000}`, `{"id":"ghost","accountId":"other"}`, `{"id":"ghost","earnedAt":1}`} {
		request(t, server, claim, invalid, member, 400)
	}
	check(member, nil)
	const avatar = "/api/auth/avatar"
	request(t, server, avatar, `{"avatar":{"fur":"ghost"}}`, member, 403)
	request(t, server, avatar, `{"avatar":{"decoration":"robot"}}`, member, 403)
	var claimedAt int64
	for range 2 {
		data, _ := request(t, server, claim, body, member, 200)
		var profile struct {
			account.Stats
			AccountID      string
			Shop           []account.ShopItem
			PerkConditions map[string]map[string]string
		}
		if err := json.Unmarshal(data, &profile); err != nil {
			t.Fatal(err)
		}
		a := profile.Achievements["ghost"]
		if profile.AccountID != owner.ID || len(profile.Shop) == 0 || len(profile.PerkConditions) != 2 ||
			a.EarnedAt != win.At || a.Coins != 5 || a.ClaimedAt == 0 || claimedAt != 0 && a.ClaimedAt != claimedAt ||
			profile.Inventory["ghost"].GrantedAt != a.ClaimedAt || len(profile.Inventory) != 1 || *profile.Coins != 15 {
			t.Fatal("claim response must be a fresh profile and safe to retry", profile)
		}
		claimedAt = a.ClaimedAt
	}
	request(t, server, avatar, `{"avatar":{"fur":"ghost"}}`, member, 200)
	request(t, server, avatar, `{"avatar":{"fur":"superghost"}}`, member, 403)
	request(t, server, claim, `{"id":"decoration:robot"}`, member, 200)
	request(t, server, avatar, `{"avatar":{"fur":"ghost","decoration":"robot"}}`, member, 200)
	check(other, nil)
}
