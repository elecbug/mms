package transport

import (
	"encoding/json"
	"maps"
	"net/http"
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
		if profile.HighestWing != 0 || profile.QuickBoards != nil || !maps.Equal(profile.PendingPerks, want) {
			t.Fatal("wrong lobby notices", profile.PendingPerks)
		}
		if cookie != member {
			if len(profile.PerkConditions) != 0 {
				t.Fatal("unearned conditions leaked")
			}
			return
		}
		if len(profile.PerkConditions) != 2 {
			t.Fatal("missing or unearned conditions", profile.PerkConditions)
		}
		for _, id := range []string{"ghost", "superghost"} {
			if profile.Inventory[id].GrantedAt != win.At || profile.PerkConditions[id]["ko"] == "" || profile.PerkConditions[id]["en"] == "" {
				t.Fatal("missing ownership or condition", id)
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
}
