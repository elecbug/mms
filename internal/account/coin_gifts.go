package account

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrCoinGiftAmount   = errors.New("코인은 한 번에 1개부터 100,000개까지 정수로 입력해 주세요.")
	ErrCoinGiftRequest  = errors.New("코인 선물 요청 번호를 확인해 주세요.")
	ErrCoinGiftConflict = errors.New("다른 코인 선물에 사용한 요청 번호예요.")
	ErrCoinGiftBalance  = errors.New("받는 회원의 코인 보유 한도를 초과해요.")

	validCoinGiftID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
)

// Keep every balance exactly representable by both Go and the browser.
const maxCoinBalance = min(int64(math.MaxInt), 1<<53-1)

func (s *Service) SendCoins(ctx context.Context, token, name string, amount int, requestID string) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, senderID string) error {
		if amount < 1 || amount > 100000 {
			return ErrCoinGiftAmount
		}
		if !validCoinGiftID.MatchString(requestID) {
			return ErrCoinGiftRequest
		}
		id, err := recipientID(tx, senderID, name)
		if err != nil {
			return err
		}

		// Retrying after a lost response must not issue a second gift. Bind
		// each request to a stable account, even if a nickname is reused.
		key := "mms_attempts/" + digest("coin-gift:"+senderID+":"+requestID)
		receipt := digest(id + ":" + strconv.Itoa(amount))
		var previous string
		if found, err := tx.Get(key, &previous); err != nil {
			return err
		} else if found {
			if previous != receipt {
				return ErrCoinGiftConflict
			}
			return nil
		}

		now := time.Now()
		var box mailbox
		if err := box.prepareDelivery(tx, id, InboxEntry{Coins: amount}, now.UnixMilli()); err != nil {
			return err
		}
		_, err = updateCoins(tx, "mms_stats/"+id, func(stats *Stats) error {
			if *stats.Coins < 0 || int64(*stats.Coins) > maxCoinBalance-int64(amount) {
				return ErrCoinGiftBalance
			}
			*stats.Coins += amount
			return nil
		})
		if err == ErrSession {
			return ErrGiftRecipient
		}
		if err != nil {
			return err
		}
		if err := tx.Put(inboxKey(id), box, time.Time{}); err != nil {
			return err
		}
		return tx.Put(key, receipt, now.Add(24*time.Hour))
	})
}
