//go:build unit

package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type balanceNotifyTestUserReader struct {
	user *User
	err  error
}

func (r *balanceNotifyTestUserReader) GetByID(context.Context, int64) (*User, error) {
	return r.user, r.err
}

type balanceNotifyTestStore struct {
	claimResult  bool
	claimKey     string
	claims       int
	releases     int
	marks        int
	resets       int
	logs         []BalanceNotifyEmailLog
	candidateIDs []int64
}

type blockingBalanceNotifyTestStore struct {
	*balanceNotifyTestStore
	started chan struct{}
	once    sync.Once
}

func (s *blockingBalanceNotifyTestStore) ListBalanceNotifyCandidateIDs(ctx context.Context, _ int64, _ int, _ float64) ([]int64, error) {
	s.once.Do(func() { close(s.started) })
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *balanceNotifyTestStore) ListBalanceNotifyCandidateIDs(_ context.Context, afterID int64, _ int, _ float64) ([]int64, error) {
	result := make([]int64, 0, len(s.candidateIDs))
	for _, id := range s.candidateIDs {
		if id > afterID {
			result = append(result, id)
		}
	}
	return result, nil
}

func (s *balanceNotifyTestStore) ResetRecoveredBalanceNotifyCycles(context.Context, float64) error {
	return nil
}

func (s *balanceNotifyTestStore) ClaimBalanceNotifyCycle(_ context.Context, _ int64, _ float64, _ string, _ time.Duration) (string, bool, error) {
	s.claims++
	if !s.claimResult {
		return "", false, nil
	}
	return s.claimKey, true, nil
}

func (s *balanceNotifyTestStore) MarkBalanceNotifyCycleSent(context.Context, int64, string) error {
	s.marks++
	return nil
}

func (s *balanceNotifyTestStore) ReleaseBalanceNotifyCycleClaim(context.Context, int64, string) error {
	s.releases++
	return nil
}

func (s *balanceNotifyTestStore) ResetBalanceNotifyCycle(context.Context, int64) error {
	s.resets++
	return nil
}

func (s *balanceNotifyTestStore) CreateBalanceNotifyEmailLog(_ context.Context, record *BalanceNotifyEmailLog) error {
	s.logs = append(s.logs, *record)
	return nil
}

func (s *balanceNotifyTestStore) ListBalanceNotifyEmailLogs(context.Context, BalanceNotifyEmailFilter) ([]BalanceNotifyEmailLog, int64, error) {
	return nil, 0, nil
}

func (s *balanceNotifyTestStore) GetBalanceNotifyEmailLog(context.Context, int64) (*BalanceNotifyEmailLog, error) {
	return nil, ErrBalanceNotifyEmailNotFound
}

func newBalanceNotifyEvaluatorForTest(user *User) (*BalanceNotifyService, *balanceNotifyTestStore, *mockSettingRepo) {
	settings := newMockSettingRepo()
	settings.data[SettingKeyBalanceLowNotifyEnabled] = "true"
	settings.data[SettingKeyBalanceLowNotifyThreshold] = "10"
	settings.data[SettingKeySiteName] = "TestSite"
	svc := NewBalanceNotifyService(nil, settings, nil)
	store := &balanceNotifyTestStore{claimResult: true, claimKey: "cycle-1"}
	svc.SetBalanceNotifyStore(store)
	svc.SetBalanceNotifyUserReader(&balanceNotifyTestUserReader{user: user})
	return svc, store, settings
}

func TestEvaluateBalanceReminder_RecoveredBalanceResetsCycle(t *testing.T) {
	svc, store, _ := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 10, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	svc.evaluateBalanceReminder(context.Background(), 7, BalanceNotifyTriggerScheduled, "")
	require.Equal(t, 1, store.resets)
	require.Zero(t, store.claims)
}

func TestEvaluateBalanceReminder_PriorBalanceAboveThresholdRearmsFastReEntry(t *testing.T) {
	svc, store, _ := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	prior := 20.0
	svc.evaluateBalanceReminderWithPrior(context.Background(), 7, BalanceNotifyTriggerUsage, &prior)
	require.Equal(t, 1, store.resets)
	require.Equal(t, 1, store.claims)
}

func TestEvaluateBalanceReminder_NoRecipientReleasesClaim(t *testing.T) {
	svc, store, _ := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	svc.evaluateBalanceReminder(context.Background(), 7, BalanceNotifyTriggerScheduled, "")
	require.Equal(t, 1, store.claims)
	require.Equal(t, 1, store.releases)
	require.Zero(t, store.marks)
	require.Empty(t, store.logs)
}

func TestEvaluateBalanceReminder_FailedDeliveryReleasesClaimAndRecordsLog(t *testing.T) {
	svc, store, _ := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	svc.evaluateBalanceReminder(context.Background(), 7, BalanceNotifyTriggerUsage, "")
	require.Equal(t, 1, store.claims)
	require.Equal(t, 1, store.releases)
	require.Zero(t, store.marks)
	require.Len(t, store.logs, 1)
	require.Equal(t, BalanceNotifyStatusFailed, store.logs[0].Status)
	require.Equal(t, "u@example.com", store.logs[0].RecipientEmail)
	require.Equal(t, BalanceNotifyTriggerUsage, store.logs[0].TriggerSource)
	require.NotEmpty(t, store.logs[0].ErrorMessage)
}

func TestEvaluateBalanceReminder_ClaimLoserDoesNotSend(t *testing.T) {
	svc, store, _ := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	store.claimResult = false
	svc.evaluateBalanceReminder(context.Background(), 7, BalanceNotifyTriggerUsage, "")
	require.Equal(t, 1, store.claims)
	require.Zero(t, store.releases)
	require.Zero(t, store.marks)
	require.Empty(t, store.logs)
}

func TestRunBalanceReminderScan_EvaluatesEligibleCandidateFromDatabase(t *testing.T) {
	svc, store, settings := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	store.candidateIDs = []int64{7}
	store.claimResult = false
	settings.data[SettingKeyBalanceLowNotifyEnabled] = "true"

	svc.runBalanceReminderScanContext(context.Background())

	require.Equal(t, 1, store.claims)
}

func TestRunBalanceReminderScan_SkipsWhenGlobalDisabled(t *testing.T) {
	svc, store, settings := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	store.candidateIDs = []int64{7}
	settings.data[SettingKeyBalanceLowNotifyEnabled] = "false"

	svc.runBalanceReminderScanContext(context.Background())

	require.Zero(t, store.claims)
}

func TestBalanceNotifyServiceStopCancelsActiveScanWithinDeadline(t *testing.T) {
	svc, _, settings := newBalanceNotifyEvaluatorForTest(&User{
		ID: 7, Email: "u@example.com", Balance: 2, Status: StatusActive, BalanceNotifyEnabled: true,
	})
	settings.data[SettingKeyBalanceLowNotifyEnabled] = "true"
	store := &blockingBalanceNotifyTestStore{
		balanceNotifyTestStore: &balanceNotifyTestStore{claimResult: false},
		started:                make(chan struct{}),
	}
	svc.SetBalanceNotifyStore(store)
	svc.Start()

	select {
	case <-store.started:
	case <-time.After(2 * time.Second):
		t.Fatal("balance reminder scan did not start")
	}
	require.Equal(t, 5*time.Minute, svc.reminderScheduler.interval)

	startedAt := time.Now()
	svc.Stop()
	require.Less(t, time.Since(startedAt), 2*time.Second)
}

func TestEvaluateBalanceReminder_RecordsSuccessfulPrimaryEmailAndMarksCycle(t *testing.T) {
	ctx := context.Background()
	settings := newNotificationEmailMemorySettingRepo()
	smtpServer := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, smtpServer.settings()))
	require.NoError(t, settings.SetMultiple(ctx, map[string]string{
		SettingKeyBalanceLowNotifyEnabled:   "true",
		SettingKeyBalanceLowNotifyThreshold: "10",
		SettingKeySiteName:                  "TestSite",
	}))
	emailSvc := NewEmailService(settings, nil)
	notifyEmailSvc := NewNotificationEmailService(settings, emailSvc)
	svc := NewBalanceNotifyService(emailSvc, settings, nil)
	svc.SetNotificationEmailService(notifyEmailSvc)
	store := &balanceNotifyTestStore{claimResult: true, claimKey: "cycle-1"}
	svc.SetBalanceNotifyStore(store)
	svc.SetBalanceNotifyUserReader(&balanceNotifyTestUserReader{user: &User{
		ID: 7, Email: "primary@example.com", Username: "Alice", Balance: 2,
		Status: StatusActive, BalanceNotifyEnabled: true,
	}})

	svc.evaluateBalanceReminder(ctx, 7, BalanceNotifyTriggerScheduled, "")

	require.Equal(t, 1, store.marks)
	require.Zero(t, store.releases)
	require.Len(t, store.logs, 1)
	require.Equal(t, BalanceNotifyStatusSent, store.logs[0].Status)
	require.Equal(t, "primary@example.com", store.logs[0].RecipientEmail)
	require.Equal(t, "primary@example.com", store.logs[0].AccountEmail)
	require.NotEmpty(t, store.logs[0].Subject)
	require.Contains(t, store.logs[0].Body, "2.00")
	require.Equal(t, int64(1), smtpServer.messageCount())
}

func TestCollectBalanceNotifyRecipients_IncludesPrimaryAndDeduplicates(t *testing.T) {
	svc := &BalanceNotifyService{}
	user := &User{
		Email: " Primary@Example.com ",
		BalanceNotifyExtraEmails: []NotifyEmailEntry{
			{Email: "primary@example.com", Verified: true},
			{Email: "extra@example.com", Verified: true},
			{Email: "disabled@example.com", Verified: true, Disabled: true},
			{Email: "unverified@example.com", Verified: false},
		},
	}
	require.Equal(t, []string{"Primary@Example.com", "extra@example.com"}, svc.collectBalanceNotifyRecipients(user))
}
