package service

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	balanceReminderScanInterval   = 5 * time.Minute
	balanceReminderScanMaxRuntime = 9 * time.Minute
	balanceReminderStopTimeout    = 10 * time.Second
	balanceReminderScanLease      = 5 * time.Minute
	balanceReminderLeaderLockKey  = "balance:low:reminder:scan:leader"
	balanceReminderLeaderLockTTL  = 10 * time.Minute
	balanceReminderCandidateBatch = 200
)

type balanceReminderScheduler struct {
	svc      *BalanceNotifyService
	interval time.Duration
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// SetBalanceNotifyStore enables the durable cycle/delivery path. It is kept as
// a setter so lightweight unit tests that only exercise threshold helpers do
// not need a database.
func (s *BalanceNotifyService) SetBalanceNotifyStore(store BalanceNotifyStore) {
	if s != nil {
		s.balanceNotifyStore = store
	}
}

func (s *BalanceNotifyService) SetBalanceNotifyUserReader(reader BalanceNotifyUserReader) {
	if s != nil {
		s.balanceNotifyUserReader = reader
	}
}

func (s *BalanceNotifyService) SetBalanceNotifyLeaderLock(lockCache LeaderLockCache, db *sql.DB) {
	if s != nil {
		s.lockCache = lockCache
		s.db = db
	}
}

// SetBalanceNotifyScanInterval sets the reconciliation interval before Start.
// The immediate post-usage reminder is independent of this setting.
func (s *BalanceNotifyService) SetBalanceNotifyScanInterval(interval time.Duration) {
	if s != nil && interval > 0 {
		s.balanceReminderScanInterval = interval
	}
}

// Start launches the periodic reconciliation scan. The immediate post-usage
// check remains enabled; this scan recovers reminders skipped because of
// configuration changes, disabled instances, queue drops or SMTP failures.
func (s *BalanceNotifyService) Start() {
	if s == nil || s.balanceNotifyStore == nil || s.balanceNotifyUserReader == nil {
		return
	}
	s.startOnce.Do(func() {
		interval := s.balanceReminderScanInterval
		if interval <= 0 {
			interval = balanceReminderScanInterval
		}
		scanCtx, cancel := context.WithCancel(context.Background())
		s.reminderScheduler = &balanceReminderScheduler{
			svc:      s,
			interval: interval,
			ctx:      scanCtx,
			cancel:   cancel,
		}
		s.reminderScheduler.wg.Add(1)
		go func() {
			defer s.reminderScheduler.wg.Done()
			ticker := time.NewTicker(s.reminderScheduler.interval)
			defer ticker.Stop()
			s.runBalanceReminderScanContext(s.reminderScheduler.ctx)
			for {
				select {
				case <-ticker.C:
					s.runBalanceReminderScanContext(s.reminderScheduler.ctx)
				case <-s.reminderScheduler.ctx.Done():
					return
				}
			}
		}()
	})
}

func (s *BalanceNotifyService) runBalanceReminderScan() {
	s.runBalanceReminderScanContext(context.Background())
}

func (s *BalanceNotifyService) runBalanceReminderScanContext(parent context.Context) {
	if s == nil || s.balanceNotifyStore == nil || s.balanceNotifyUserReader == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, balanceReminderScanMaxRuntime)
	defer cancel()
	enabled, globalThreshold, _ := s.getBalanceNotifyConfig(ctx)
	if !enabled {
		return
	}
	release, ok := tryAcquireBalanceReminderLeaderLock(
		ctx, s.lockCache, s.db, balanceReminderLeaderLockKey,
		s.instanceID, balanceReminderLeaderLockTTL,
	)
	if !ok {
		return
	}
	defer release()

	if err := s.balanceNotifyStore.ResetRecoveredBalanceNotifyCycles(ctx, globalThreshold); err != nil && ctx.Err() == nil {
		slog.Error("balance reminder scan: reset recovered cycles failed", "error", err)
	}
	afterID := int64(0)
	for {
		ids, err := s.balanceNotifyStore.ListBalanceNotifyCandidateIDs(ctx, afterID, balanceReminderCandidateBatch, globalThreshold)
		if err != nil {
			if ctx.Err() == nil {
				slog.Error("balance reminder scan: list candidates failed", "error", err)
			}
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, userID := range ids {
			if ctx.Err() != nil {
				return
			}
			userCtx, userCancel := context.WithTimeout(ctx, 2*time.Minute)
			s.evaluateBalanceReminder(userCtx, userID, BalanceNotifyTriggerScheduled, "")
			userCancel()
			afterID = userID
		}
		if len(ids) < balanceReminderCandidateBatch {
			return
		}
	}
}

func newBalanceReminderCycleKey(userID int64) string {
	return "balance-low:" + uuid.NewString() + ":" + strconv.FormatInt(userID, 10)
}

// tryAcquireBalanceReminderLeaderLock prefers a PostgreSQL session advisory
// lock. Unlike a Redis TTL key, PostgreSQL releases it as soon as the owning
// connection disappears, so a new instance can resume scanning immediately
// after a restart or crash. Redis remains a fallback when PostgreSQL cannot be
// used for coordination.
func tryAcquireBalanceReminderLeaderLock(
	ctx context.Context,
	cache LeaderLockCache,
	db *sql.DB,
	key string,
	owner string,
	fallbackTTL time.Duration,
) (func(), bool) {
	if db != nil {
		release, acquired, err := tryAcquireDBAdvisoryLockWithError(ctx, db, hashAdvisoryLockID(key))
		if err == nil {
			return release, acquired
		}
		slog.Warn("balance reminder scan: database advisory lock unavailable", "error", err)
	}
	return tryAcquireSingletonLeaderLock(ctx, cache, nil, key, owner, fallbackTTL)
}
