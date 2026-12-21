package service

import (
	"context"
	"errors"
	"time"
)

const (
	BalanceNotifyTriggerUsage     = "usage"
	BalanceNotifyTriggerScheduled = "scheduled"

	BalanceNotifyStatusSent   = "sent"
	BalanceNotifyStatusFailed = "failed"
)

var ErrBalanceNotifyEmailNotFound = errors.New("balance notification email record not found")

// BalanceNotifyEmailLog is an administrator-visible delivery attempt. It keeps
// a snapshot of the billing context because the user's balance and settings
// continue to change after the email is sent.
type BalanceNotifyEmailLog struct {
	ID             int64      `json:"id"`
	UserID         *int64     `json:"user_id"`
	Username       string     `json:"username"`
	AccountEmail   string     `json:"account_email"`
	RecipientEmail string     `json:"recipient_email"`
	Balance        float64    `json:"balance"`
	Threshold      float64    `json:"threshold"`
	ThresholdType  string     `json:"threshold_type"`
	TriggerSource  string     `json:"trigger_source"`
	Status         string     `json:"status"`
	Subject        string     `json:"subject"`
	Body           string     `json:"body,omitempty"`
	ErrorMessage   string     `json:"error_message"`
	CreatedAt      time.Time  `json:"created_at"`
	SentAt         *time.Time `json:"sent_at"`
}

type BalanceNotifyEmailFilter struct {
	Page          int
	PageSize      int
	Query         string
	Status        string
	TriggerSource string
}

// BalanceNotifyStore owns the durable per-user reminder cycle and the delivery
// ledger. Keeping the cycle claim in PostgreSQL makes the immediate and
// scheduled paths safe to run concurrently and across multiple instances.
type BalanceNotifyStore interface {
	ListBalanceNotifyCandidateIDs(ctx context.Context, afterID int64, limit int, globalThreshold float64) ([]int64, error)
	ResetRecoveredBalanceNotifyCycles(ctx context.Context, globalThreshold float64) error
	ClaimBalanceNotifyCycle(ctx context.Context, userID int64, threshold float64, newKey string, lease time.Duration) (cycleKey string, claimed bool, err error)
	MarkBalanceNotifyCycleSent(ctx context.Context, userID int64, cycleKey string) error
	ReleaseBalanceNotifyCycleClaim(ctx context.Context, userID int64, cycleKey string) error
	ResetBalanceNotifyCycle(ctx context.Context, userID int64) error
	CreateBalanceNotifyEmailLog(ctx context.Context, record *BalanceNotifyEmailLog) error
	ListBalanceNotifyEmailLogs(ctx context.Context, filter BalanceNotifyEmailFilter) ([]BalanceNotifyEmailLog, int64, error)
	GetBalanceNotifyEmailLog(ctx context.Context, id int64) (*BalanceNotifyEmailLog, error)
}

// BalanceNotifyUserReader is the narrow user lookup needed by notification
// delivery. It deliberately bypasses API-key auth snapshots so user settings and
// primary-email changes take effect without waiting for cache expiry.
type BalanceNotifyUserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}
