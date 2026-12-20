package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeliverySlotsRefillWithoutWaitingForSlowPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		release := make(chan struct{})
		started := make(chan struct{}, 4)
		stopped := make(chan struct{})
		claims := 0
		go func() {
			defer close(stopped)
			runDeliveries(ctx, 2, 1, time.Hour, func(limit int) ([]func(), error) {
				if limit != 1 {
					t.Errorf("claim limit = %d, want 1", limit)
				}
				claims++
				return []func(){func() {
					started <- struct{}{}
					<-release
				}}, nil
			})
		}()
		synctest.Wait()
		if claims != 2 || len(started) != 2 {
			t.Errorf("claims=%d started=%d, want two active jobs", claims, len(started))
		}
		release <- struct{}{}
		synctest.Wait()
		if claims != 3 || len(started) != 3 {
			t.Errorf("claims=%d started=%d, want immediate refill", claims, len(started))
		}
		cancel()
		synctest.Wait()
		select {
		case <-stopped:
			t.Error("returned before running deliveries finished")
		default:
		}
		close(release)
		<-stopped
	})
}

func TestDeliveryPollBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		go runDeliveries(ctx, 2, 50, time.Second, func(limit int) ([]func(), error) {
			if limit != 2 {
				t.Errorf("claim limit = %d, want 2 free slots", limit)
			}
			calls++
			if calls == 1 {
				return nil, errors.New("temporary failure")
			}
			return nil, nil
		})
		for want := 1; want <= 3; want++ {
			synctest.Wait()
			if calls != want {
				t.Fatalf("claims = %d, want %d", calls, want)
			}
			time.Sleep(time.Second)
		}
	})
}

func TestWorkerSettingBounds(t *testing.T) {
	for input, want := range map[string]int{"": 8, "0": 8, "-1": 8, "abc": 8, "129": 8, "1": 1, "128": 128} {
		t.Setenv("PF_TEST_LIMIT", input)
		if got := setting("PF_TEST_LIMIT", 8, 128); got != want {
			t.Errorf("setting(%q) = %d, want %d", input, got, want)
		}
	}
}
