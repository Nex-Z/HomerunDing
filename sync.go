package main

import (
	"context"
	"errors"
	"log"
	"time"

	"homerunding/internal/cloud"
)

// Call under mu before replacing a session or dispatching a command.
// Wake waiters now, even if the obsolete cloud request is still running.
func (a *app) invalidateReads() {
	a.generation++
	if a.pendingSync != nil {
		close(a.pendingSync)
		a.pendingSync = nil
	}
}

// The caller owns mu on entry and return. Capture all mutable inputs before
// entering read, and validate the generation before using its result.
func readUnlocked[T any](a *app, read func() (T, error)) (T, error) {
	a.mu.Unlock()
	defer a.mu.Lock()
	return read()
}

func (a *app) poll(interval time.Duration) {
	for {
		a.pollOnce()
		time.Sleep(interval)
	}
}

func (a *app) pollOnce() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" {
		if !a.syncSnapshot() {
			return
		}
		a.publish()
		if a.reportMu.TryLock() {
			defer a.reportMu.Unlock()
			a.archive()
		}
	}
	if a.token == "" && a.checkExpiry {
		a.checkSessionNotice(push)
		a.publish()
	}
}

// Manual and scheduled syncs share one read. Called with mu held.
// A command or session change supersedes even a late session error.
func (a *app) syncSnapshot() bool {
	token, generation := a.token, a.generation
	if pending := a.pendingSync; pending != nil {
		a.mu.Unlock()
		<-pending
		a.mu.Lock()
		return generation == a.generation
	}
	pending := make(chan struct{})
	a.pendingSync = pending
	defer func() {
		if a.pendingSync == pending {
			close(pending)
			a.pendingSync = nil
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	snapshot, err := readUnlocked(a, func() (cloud.Snapshot, error) {
		return a.c.Sync(ctx, token)
	})
	if generation != a.generation {
		return false
	}
	a.applyRefresh(ctx, snapshot, err)
	return true
}

// Keep a command and its readback in the same critical section.
func (a *app) refreshLocked() {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	s, err := a.c.Sync(ctx, a.token)
	a.applyRefresh(ctx, s, err)
}

func (a *app) applyRefresh(ctx context.Context, s cloud.Snapshot, e error) {
	if e != nil {
		if errors.Is(e, cloud.ErrSession) {
			if err := a.expireSession(); err != nil {
				a.problem = err.Error()
				return
			}
			return
		}
		a.checkSyncNotice(false, time.Now(), push)
		log.Print("sync failed: ", e)
		a.problem = e.Error()
		return
	}
	_, e = a.db.Exec(ctx, saveSnapshot, s.At, s.Families, s)
	if e != nil {
		a.problem = "同步结果写入数据库失败"
		return
	}
	a.snapshot = &s
	a.problem = ""
	a.notify()
}

const saveSnapshot = `with changed as (
 insert into ding.history(observed_at,families)
 select $1,coalesce($2::jsonb,'[]'::jsonb) from ding.state where singleton and
 (snapshot is null or snapshot->'Families' is distinct from ($3::jsonb)->'Families'
 or ((snapshot->>'At')::timestamptz at time zone 'Asia/Shanghai')::date
 is distinct from ($1::timestamptz at time zone 'Asia/Shanghai')::date))
 update ding.state set snapshot=$3,revision=revision+1 where singleton`
