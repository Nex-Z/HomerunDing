package main

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"homerunding/internal/cloud"
)

// No polling, listeners, commands or notification delivery during a restore drill.
func (a *app) verifyStore(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return errors.New("无法建立只读数据库事务")
	}
	defer tx.Rollback(ctx)
	var session, config []byte
	var snapshot *cloud.Snapshot
	var history, reports, commands int64
	var permitted bool
	err = tx.QueryRow(ctx, `select s.session,s.snapshot,n.config,
 (select count(*) from ding.history),(select count(*) from ding.reports),(select count(*) from ding.commands),
 has_table_privilege('ding.state','UPDATE') and has_table_privilege('ding.notifications','UPDATE')
 and has_table_privilege('ding.history','INSERT')
 and has_sequence_privilege(pg_get_serial_sequence('ding.history','id'),'USAGE')
 and has_table_privilege('ding.reports','INSERT') and has_table_privilege('ding.reports','UPDATE')
 and has_table_privilege('ding.commands','INSERT') and has_table_privilege('ding.commands','UPDATE')
 from ding.state s cross join ding.notifications n where s.singleton and n.singleton`).Scan(&session, &snapshot, &config, &history, &reports, &commands, &permitted)
	if err != nil {
		return errors.New("数据库结构、快照或读取权限检查失败")
	}
	if !permitted {
		return errors.New("应用角色缺少运行所需的写入权限")
	}
	if err := verifySecrets(a.box, session, config); err != nil {
		return err
	}
	devices, pets := 0, 0
	if snapshot != nil {
		for _, f := range snapshot.Families {
			devices += len(f.Devices)
			pets += len(f.Pets)
		}
	}
	fmt.Printf("只读检查通过。设备 %d，宠物 %d，历史快照 %d，报表 %d，操作记录 %d。\n", devices, pets, history, reports, commands)
	fmt.Printf("存在可解密会话 %t，存在可解密通知配置 %t。未连接霍曼云或 Bark。\n", len(session) > 0, len(config) > 0)
	return nil
}
func verifySecrets(box cipher.AEAD, session, config []byte) error {
	if len(session) > 0 {
		plain, err := box.Open(nil, nil, session, nil)
		if err != nil || len(plain) == 0 {
			return errors.New("会话与本地密钥不匹配或已损坏")
		}
	}
	if len(config) > 0 {
		plain, err := box.Open(nil, nil, config, []byte("bark"))
		var b *barkState
		if err != nil || json.Unmarshal(plain, &b) != nil || b == nil {
			return errors.New("通知配置无法解密或解析")
		}
	}
	return nil
}
