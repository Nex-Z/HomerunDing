package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

type commandReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Check before cloud preflight for fast feedback and again under the device
// lock. Only the final insert authorizes a send. Never expose another device's log.
func commandConflict(ctx context.Context, db commandReader, serial, id string) error {
	var previous string
	var wait int
	err := db.QueryRow(ctx, `select
 coalesce((select outcome from ding.commands where request_id=nullif($2::text,'')::uuid and device=$1),''),
 coalesce((select ceil(extract(epoch from sent_at+interval '60 seconds'-statement_timestamp()))::int
 from ding.commands where device=$1 and outcome<>'not_sent'
 and sent_at>statement_timestamp()-interval '60 seconds' order by sent_at desc limit 1),0)`, serial, id).Scan(&previous, &wait)
	if err != nil {
		return errors.New("无法核对操作记录，请先查看设备日志，勿重复提交")
	}
	if previous != "" {
		status := map[string]string{"accepted": "云端已受理，执行情况待核对", "verified": "设置已回读一致", "not_sent": "原操作未下发"}[previous]
		if status == "" {
			status = "原操作可能仍在执行，结果未知"
		}
		return fmt.Errorf("同一请求已有记录，本次未重复下发。%s，请查看操作日志", status)
	}
	if wait > 0 {
		return fmt.Errorf("这台设备刚有操作，请先核对操作日志。约 %d 秒后可重新检查", wait)
	}
	return nil
}

func timelyAction(action string, received time.Time) error {
	switch action {
	case "feed", "clean", "fill":
		if time.Since(received) > 30*time.Second {
			return errors.New("本次确认等待过久，未下发新指令。请重新检查设备和现场")
		}
	}
	return nil
}

func (a *app) reserve(ctx context.Context, b input, serial, label string, received time.Time) error {
	tx, e := a.db.Begin(ctx)
	if e != nil {
		return errors.New("无法记录操作")
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(ctx, "select pg_advisory_xact_lock(hashtext($1))", serial); e != nil {
		return errors.New("设备锁不可用")
	}
	if e = commandConflict(ctx, tx, serial, b.RequestID); e != nil {
		return e
	}
	if e = timelyAction(b.Action, received); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, reserveCommand, b.RequestID, serial, label, b.Portions)
	if e != nil || tag.RowsAffected() != 1 {
		return errors.New("未能登记新操作，请核对已有日志，勿重复提交")
	}
	if lines := commandIntent(b); len(lines) > 0 {
		raw, _ := json.Marshal(lines)
		_, err := tx.Exec(ctx, `insert into ding.reports(family,subject,metric,period,payload,fetched_at) values($1,$2,'commandIntent',($3::uuid)::text,$4,now())`, b.Family, serial, b.RequestID, raw)
		if err != nil {
			return errors.New("无法保存待核对的设置，本次未下发")
		}
	}
	if tx.Commit(ctx) != nil {
		return errors.New("无法确认操作登记结果，请先核对日志和设备")
	}
	return nil
}
