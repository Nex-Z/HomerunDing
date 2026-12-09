package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"time"
)

// The encrypted session changes on every login, even if the cloud reuses a token.
type syncNotice struct {
	Session                      [32]byte
	First, Last, Recovered, Next time.Time
	Sent                         bool
}

func (b *barkState) observeSync(ctx context.Context, session [32]byte, now time.Time, healthy bool, send noticeSender) bool {
	previous := b.Outage
	n := &b.Outage
	if n.Session != session || now.Before(n.Last) {
		*n = syncNotice{}
	}
	if !b.Rules.Enabled || !b.Rules.SyncInterrupted || b.Key == "" {
		*n = syncNotice{}
		return previous != *n
	}
	if !healthy {
		if n.First.IsZero() || !n.Recovered.IsZero() {
			*n = syncNotice{Session: session, First: now}
		}
		n.Last = now
		if n.Sent || now.Sub(n.First) < 10*time.Minute || now.Before(n.Next) {
			return previous != *n
		}
	} else {
		if n.First.IsZero() {
			return previous != *n
		}
		// Only report a prolonged interruption confirmed by multiple failed polls.
		if n.Last.Sub(n.First) < 10*time.Minute || (n.Sent && !b.Rules.Recovery) {
			*n = syncNotice{}
			return previous != *n
		}
		if n.Recovered.IsZero() {
			n.Recovered = now
			n.Next = time.Time{}
		}
		if now.Sub(n.Recovered) >= 24*time.Hour {
			*n = syncNotice{}
			return true
		}
		if now.Before(n.Next) {
			return previous != *n
		}
	}
	title := "霍曼同步中断"
	body := "自 " + n.First.In(china).Format("01 月 02 日 15:04") + " 起多次同步失败，设备状态和自动提醒可能滞后。请检查面板与网络。"
	if healthy {
		title = "霍曼同步已恢复"
		body = fmt.Sprintf("从首次同步失败到再次成功约 %d 分钟。中断期间的设备动态可能不完整。", int(n.Recovered.Sub(n.First)/time.Minute))
	}
	if err := send(ctx, b.base(), b.Key, "HomerunDing · "+title, body); err != nil {
		n.Next = now.Add(15 * time.Minute)
		b.record(title + "提醒未确认送达，稍后重试")
	} else {
		b.record(body)
		if healthy {
			*n = syncNotice{}
		} else {
			n.Sent = true
		}
	}
	return true
}

func (a *app) checkSyncNotice(healthy bool, now time.Time, send noticeSender) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(context.Background())
	var sealed []byte
	if tx.QueryRow(ctx, "select session from ding.state where singleton and session is not null for share").Scan(&sealed) != nil {
		return
	}
	plain, err := a.box.Open(nil, nil, sealed, nil)
	if err != nil || string(plain) != a.token {
		return
	}
	b, err := a.loadBark(ctx, tx)
	if err != nil {
		return
	}
	if b.observeSync(ctx, sha256.Sum256(sealed), now, healthy, send) {
		if a.saveBark(ctx, tx, b) != nil || tx.Commit(ctx) != nil {
			log.Print("无法保存同步中断提醒状态")
		}
	}
}
