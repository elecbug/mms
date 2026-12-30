package account

import "time"

// Keep undiscovered conditions out of both the public client bundle and the
// profile. Send both languages so a returning player can switch in place.
func (s *Stats) PerkConditions() map[string]map[string]string {
	now := time.Now().UnixMilli()
	text := make(map[string]map[string]string)
	add := func(r reward, ko, en string) {
		if s.Achievements[r.id].EarnedAt > 0 || s.Inventory[r.id].active(now) {
			text[r.id] = map[string]string{"ko": ko, "en": en}
		}
	}
	add(coinGlasses, "코인 1,000개 이상 보유",
		"Hold at least 1,000 coins.")
	add(mineDetector, "사람끼리 일반 모드 공개 대전에서 지뢰를 가장 많이 밟고 승리 (공동 1위 제외)",
		"Win a Normal public match against people with more mine hits than anyone else.")
	add(laserGlasses, "6단계 이상 AI 세 명을 상대로 혼자 누적 10승",
		"Win 10 matches solo against three AI players at level 6 or higher.")
	add(comebackHat, "사람끼리 4인 공개 대전에서 안전한 칸이 절반 열렸을 때 단독 꼴찌였다가 역전승",
		"Beat three players in a public match after trailing all of them when half the safe tiles were open.")
	add(ghostCat, "사람끼리 하드코어 4인 공개 대전에서 상대 세 명이 모두 지뢰로 탈락해 승리",
		"Win a four-player Hardcore public match when all three human rivals hit mines.")
	add(superGhostCat, "사람끼리 하드코어 4인 공개 대전에서 칸을 열거나 표시하지 않은 채 상대 세 명이 모두 지뢰로 탈락해 승리",
		"Win a Hardcore public match without opening or marking a tile when all three human rivals hit mines.")
	add(scopeGlasses, "사람끼리 공개 대전에서 깃발 30개 이상을 하나도 틀리지 않고 꽂은 채 승리",
		"Win a public match against people with at least 30 flags and none misplaced.")
	add(cosmosEffect, "사람끼리 공개 대전에서 일반과 하드코어 두 모드로 각각 보드 6종 모두 승리",
		"Win public matches against people on all six boards in both Normal and Hardcore.")
	add(hourglass, "사람끼리 일반 모드 공개 대전에서 30초 이상 아무도 안전한 칸을 열지 않은 뒤 대기 보너스를 받고 승리",
		"Win a Normal public match against people after collecting the bonus following at least 30 seconds without a safe move.")
	add(battlefield, "100×100 보드에서 사람끼리 일반 모드 공개 대전 승리",
		"Win a Normal public match against people on a 100×100 board.")
	return text
}
