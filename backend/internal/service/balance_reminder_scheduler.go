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
	balanceReminderScanInterval   = time.Minute
	balanceReminderScanLease      = 5 * time.Minute
	balanceReminderLeaderLockKey  = "balance:low:reminder:scan:leader"
	balanceReminderLeaderLockTTL  = 10 * time.Minute
	balanceReminderCandidateBatch = 200
)

type balanceReminderScheduler struct {
	svc      *BalanceNotifyService
	interval time.Duration
	stopCh   chan struct{}
	stopOnce sync.Once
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

// Start launches the periodic reconciliation scan. The immediate post-usage
// check remains enabled; this scan recovers reminders skipped because of
// configuration changes, disabled instances, queue drops or SMTP failures.
func (s *BalanceNotifyService) Start() {
	if s == nil || s.balanceNotifyStore == nil || s.balanceNotifyUserReader == nil {
		return
	}
	s.startOnce.Do(func() {
		stopCh := make(chan struct{})
		s.reminderScheduler = &balanceReminderScheduler{
			svc:      s,
			interval: balanceReminderScanInterval,
			stopCh:   stopCh,
		}
		s.reminderScheduler.wg.Add(1)
		go func() {
			defer s.reminderScheduler.wg.Done()
			ticker := time.NewTicker(s.reminderScheduler.interval)
			defer ticker.Stop()
			s.runBalanceReminderScan()
			for {
				select {
				case <-ticker.C:
					s.runBalanceReminderScan()
				case <-stopCh:
					return
				}
			}
		}()
	})
}

func (s *BalanceNotifyService) runBalanceReminderScan() {
	if s == nil || s.balanceNotifyStore == nil || s.balanceNotifyUserReader == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Minute)
	defer cancel()
	enabled, globalThreshold, _ := s.getBalanceNotifyConfig(ctx)
	if !enabled {
		return
	}
	release, ok := tryAcquireSingletonLeaderLock(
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
