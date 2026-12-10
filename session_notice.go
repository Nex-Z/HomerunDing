package main

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"log"
	"time"
)

// Bind the expiry to the exact disconnected state. A new login or voluntary
// logout advances the revision and invalidates any outstanding reminder.
type noticeSender func(context.Context, string, string, string, string) error
type expiryNotice struct {
	Revision int64
	At, Next time.Time
	Pending  bool
}

const expiryText = "霍曼登录已失效，设备同步和自动提醒已暂停。历史记录仍保留。请重新登录面板。若手机也在用同一账号，建议通过家庭共享给面板单独登录。"

func (a *app) markExpired(ctx context.Context, tx pgx.Tx, now time.Time) error {
	var revision int64
	if err := tx.QueryRow(ctx, "update ding.state set session=null,snapshot=null,revision=revision+1 where singleton returning revision").Scan(&revision); err != nil {
		return err
	}
	b, err := a.loadBark(ctx, tx)
	if err != nil {
		return err
	}
	b.Expiry = expiryNotice{Revision: revision, At: now, Pending: b.Rules.Enabled && b.Rules.SessionExpired && b.Key != ""}
	return a.saveBark(ctx, tx, b)
}
func (a *app) expireSession() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err == nil {
		err = a.markExpired(ctx, tx, time.Now())
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			tx.Rollback(context.Background())
		}
	}
	if err != nil {
		// A damaged notification configuration must not keep a rejected token active.
		log.Print("无法保存登录失效提醒")
		if a.session(ctx, "") != nil {
			return errors.New("无法清除失效会话，将在下次同步重试")
		}
	}
	a.token = ""
	a.snapshot = nil
	a.problem = expiryText
	a.checkExpiry = true
	return nil
}
func (b *barkState) deliverExpiry(ctx context.Context, revision int64, now time.Time, send noticeSender) bool {
	e := &b.Expiry
	if e.Revision != revision || e.At.IsZero() || !e.Pending || !b.Rules.Enabled || !b.Rules.SessionExpired || b.Key == "" || now.Sub(e.At) >= 24*time.Hour || now.Before(e.Next) {
		return false
	}
	if err := send(ctx, b.base(), b.Key, "HomerunDing · 请重新登录", expiryText); err != nil {
		e.Next = now.Add(15 * time.Minute)
		b.record("登录失效提醒未送达，稍后重试")
	} else {
		e.Pending = false
		b.record("登录失效提醒已受理")
	}
	return true
}
func (a *app) checkSessionNotice(send noticeSender) {
	if a.token != "" || !a.checkExpiry {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(context.Background())
	var revision int64
	err = tx.QueryRow(ctx, "select revision from ding.state where singleton and session is null for share").Scan(&revision)
	if err != nil {
		return
	}
	b, err := a.loadBark(ctx, tx)
	if err != nil {
		return
	}
	if b.Expiry.Revision != revision || b.Expiry.At.IsZero() {
		a.checkExpiry = false
		return
	}
	a.problem = b.Expiry.At.In(china).Format("01 月 02 日 15:04") + " · " + expiryText
	now := time.Now()
	if b.deliverExpiry(ctx, revision, now, send) {
		if a.saveBark(ctx, tx, b) != nil || tx.Commit(ctx) != nil {
			log.Print("无法保存登录失效推送状态")
			return
		}
	}
	a.checkExpiry = b.Expiry.Pending && b.Rules.Enabled && b.Rules.SessionExpired && now.Sub(b.Expiry.At) < 24*time.Hour
}
