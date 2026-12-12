package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"homerunding/internal/cloud"
)

// Intercept all cloud traffic. A delayed 401 must not expire a newer login,
// even if the cloud reissued the same token.
func TestDelayedCloudRead(t *testing.T) {
	for _, kind := range []string{"sync", "manual", "report"} {
		t.Run(kind, func(t *testing.T) {
			client, err := cloud.New(cloud.Profile{AppID: "test", Key: "test", Salt: "test", Secret: "test", Header: "test"}, "test")
			if err != nil {
				t.Fatal(err)
			}
			a := &app{c: client, token: "test", snapshot: &cloud.Snapshot{
				Families: []cloud.Family{{ID: "home", Devices: []cloud.Device{{Serial: "box"}}}},
			}}
			started, release := make(chan struct{}), make(chan struct{})
			original := http.DefaultTransport
			defer func() { http.DefaultTransport = original }()
			http.DefaultTransport = isolatedTransport(func(r *http.Request) (*http.Response, error) {
				close(started)
				<-release
				return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(""))}, nil
			})
			done := make(chan error, 1)
			go func() {
				if kind == "sync" {
					a.pollOnce()
					done <- nil
					return
				}
				if kind == "manual" {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.syncSnapshot() {
						t.Error("manual sync accepted obsolete response")
					}
					done <- nil
					return
				}
				a.reportMu.Lock()
				defer a.reportMu.Unlock()
				a.mu.Lock()
				defer a.mu.Unlock()
				_, err := a.report(context.Background(), input{Family: "home", Subject: "box", Metric: "events", Period: "2026-01-01"})
				done <- err
			}()
			select {
			case <-started:
			case err := <-done:
				t.Fatalf("read ended before cloud request: %v", err)
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("cloud request did not start")
			}
			if !a.mu.TryLock() {
				close(release)
				t.Fatal("slow cloud read blocked commands")
			}
			a.invalidateReads()
			a.problem = "new session"
			a.mu.Unlock()
			close(release)
			err = <-done
			if kind == "report" && err != errReportChanged {
				t.Fatalf("expected stale report rejection, got %v", err)
			}
			if a.problem != "new session" || a.token != "test" {
				t.Fatal("late response changed the new session")
			}
		})
	}
}

// The second reader must wait without holding mu and wake immediately on
// invalidation, before the old transport returns.
func TestSharedSyncInvalidation(t *testing.T) {
	a := &app{pendingSync: make(chan struct{})}
	a.mu.Lock()
	done := make(chan bool, 1)
	go func() {
		defer a.mu.Unlock()
		done <- a.syncSnapshot()
	}()
	a.mu.Lock()
	a.invalidateReads()
	a.mu.Unlock()
	select {
	case applied := <-done:
		if applied {
			t.Fatal("waiter accepted a superseded sync")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("waiter did not wake after invalidation")
	}
}
