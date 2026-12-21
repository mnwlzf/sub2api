package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type balanceNotifyRepository struct {
	db *sql.DB
}

func NewBalanceNotifyRepository(db *sql.DB) service.BalanceNotifyStore {
	return &balanceNotifyRepository{db: db}
}

func (r *balanceNotifyRepository) ListBalanceNotifyCandidateIDs(ctx context.Context, afterID int64, limit int, globalThreshold float64) ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("balance notify repository db is nil")
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id
		FROM users
		WHERE id > $2
		  AND deleted_at IS NULL
		  AND status = 'active'
		  AND balance_notify_enabled = true
		  AND balance_notify_eligible_at IS NOT NULL
		  AND balance < (
			CASE
				WHEN balance_notify_threshold IS NULL THEN $1::numeric
				WHEN balance_notify_threshold_type = 'percentage'
					THEN total_recharged * balance_notify_threshold / 100
				ELSE balance_notify_threshold
			END
		  )
		  AND (
			CASE
				WHEN balance_notify_threshold IS NULL THEN $1::numeric
				WHEN balance_notify_threshold_type = 'percentage'
					THEN total_recharged * balance_notify_threshold / 100
				ELSE balance_notify_threshold
			END
		  ) > 0
		  AND (
			balance_notify_cycle_threshold IS NULL
			OR balance_notify_cycle_threshold IS DISTINCT FROM (
				CASE
					WHEN balance_notify_threshold IS NULL THEN $1::numeric
					WHEN balance_notify_threshold_type = 'percentage'
						THEN total_recharged * balance_notify_threshold / 100
					ELSE balance_notify_threshold
				END
			)
			OR (
				balance_notify_notified_at IS NULL
				AND (balance_notify_lease_until IS NULL OR balance_notify_lease_until <= NOW())
			)
		  )
		ORDER BY id
		LIMIT $3
	`, globalThreshold, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *balanceNotifyRepository) ResetRecoveredBalanceNotifyCycles(ctx context.Context, globalThreshold float64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET balance_notify_cycle_threshold = NULL,
			balance_notify_cycle_key = NULL,
			balance_notify_notified_at = NULL,
			balance_notify_lease_until = NULL
		WHERE deleted_at IS NULL
		  AND balance_notify_cycle_key IS NOT NULL
		  AND balance >= (
			CASE
				WHEN balance_notify_threshold IS NULL THEN $1::numeric
				WHEN balance_notify_threshold_type = 'percentage'
					THEN total_recharged * balance_notify_threshold / 100
				ELSE balance_notify_threshold
			END
		  )
	`, globalThreshold)
	return err
}

func (r *balanceNotifyRepository) ClaimBalanceNotifyCycle(
	ctx context.Context,
	userID int64,
	threshold float64,
	newKey string,
	lease time.Duration,
) (string, bool, error) {
	if r == nil || r.db == nil {
		return "", false, errors.New("balance notify repository db is nil")
	}
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	var cycleKey string
	err := r.db.QueryRowContext(ctx, `
		UPDATE users
		SET balance_notify_cycle_key = CASE
				WHEN balance_notify_cycle_threshold IS DISTINCT FROM $2::numeric
					OR balance_notify_cycle_key IS NULL
				THEN $3
				ELSE balance_notify_cycle_key
			END,
			balance_notify_notified_at = CASE
				WHEN balance_notify_cycle_threshold IS DISTINCT FROM $2::numeric THEN NULL
				ELSE balance_notify_notified_at
			END,
			balance_notify_cycle_threshold = $2::numeric,
			balance_notify_lease_until = NOW() + ($4::bigint * interval '1 millisecond')
		WHERE id = $1
		  AND deleted_at IS NULL
		  AND status = 'active'
		  AND balance_notify_enabled = true
		  AND balance_notify_eligible_at IS NOT NULL
		  AND balance < $2::numeric
		  AND (
			balance_notify_cycle_threshold IS DISTINCT FROM $2::numeric
			OR (
				balance_notify_notified_at IS NULL
				AND (balance_notify_lease_until IS NULL OR balance_notify_lease_until <= NOW())
			)
		  )
		RETURNING balance_notify_cycle_key
	`, userID, threshold, newKey, lease.Milliseconds()).Scan(&cycleKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return cycleKey, true, nil
}

func (r *balanceNotifyRepository) MarkBalanceNotifyCycleSent(ctx context.Context, userID int64, cycleKey string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET balance_notify_notified_at = NOW(),
			balance_notify_lease_until = NULL
		WHERE id = $1 AND balance_notify_cycle_key = $2
	`, userID, cycleKey)
	return err
}

func (r *balanceNotifyRepository) ReleaseBalanceNotifyCycleClaim(ctx context.Context, userID int64, cycleKey string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET balance_notify_lease_until = NULL
		WHERE id = $1
		  AND balance_notify_cycle_key = $2
		  AND balance_notify_notified_at IS NULL
	`, userID, cycleKey)
	return err
}

func (r *balanceNotifyRepository) ResetBalanceNotifyCycle(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET balance_notify_cycle_threshold = NULL,
			balance_notify_cycle_key = NULL,
			balance_notify_notified_at = NULL,
			balance_notify_lease_until = NULL
		WHERE id = $1
	`, userID)
	return err
}

func (r *balanceNotifyRepository) CreateBalanceNotifyEmailLog(ctx context.Context, record *service.BalanceNotifyEmailLog) error {
	if record == nil {
		return errors.New("balance notify email log is nil")
	}
	return r.db.QueryRowContext(ctx, `
		INSERT INTO balance_notify_email_logs (
			user_id, username, account_email, recipient_email, balance, threshold,
			threshold_type, trigger_source, status, subject, body, error_message, sent_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id, created_at
	`,
		record.UserID,
		record.Username,
		record.AccountEmail,
		record.RecipientEmail,
		record.Balance,
		record.Threshold,
		record.ThresholdType,
		record.TriggerSource,
		record.Status,
		record.Subject,
		record.Body,
		record.ErrorMessage,
		record.SentAt,
	).Scan(&record.ID, &record.CreatedAt)
}

const balanceNotifyLogColumns = `
	id, user_id, username, account_email, recipient_email, balance, threshold,
	threshold_type, trigger_source, status, subject, COALESCE(body, ''),
	error_message, created_at, sent_at
`

func scanBalanceNotifyEmailLog(scanner interface{ Scan(...any) error }, record *service.BalanceNotifyEmailLog) error {
	return scanner.Scan(
		&record.ID,
		&record.UserID,
		&record.Username,
		&record.AccountEmail,
		&record.RecipientEmail,
		&record.Balance,
		&record.Threshold,
		&record.ThresholdType,
		&record.TriggerSource,
		&record.Status,
		&record.Subject,
		&record.Body,
		&record.ErrorMessage,
		&record.CreatedAt,
		&record.SentAt,
	)
}

func (r *balanceNotifyRepository) ListBalanceNotifyEmailLogs(ctx context.Context, filter service.BalanceNotifyEmailFilter) ([]service.BalanceNotifyEmailLog, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}

	conditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		pattern := "%" + query + "%"
		idArg := addArg(pattern)
		conditions = append(conditions, fmt.Sprintf(
			"(username ILIKE %s OR account_email ILIKE %s OR recipient_email ILIKE %s OR CAST(user_id AS TEXT) ILIKE %s OR subject ILIKE %s)",
			idArg, idArg, idArg, idArg, idArg,
		))
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		conditions = append(conditions, "status = "+addArg(status))
	}
	if source := strings.TrimSpace(filter.TriggerSource); source != "" {
		conditions = append(conditions, "trigger_source = "+addArg(source))
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}

	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM balance_notify_email_logs"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limitArg := addArg(filter.PageSize)
	offsetArg := addArg((filter.Page - 1) * filter.PageSize)
	query := `
		SELECT ` + balanceNotifyLogColumns + `
		FROM balance_notify_email_logs` + where + `
		ORDER BY created_at DESC, id DESC
		LIMIT ` + limitArg + ` OFFSET ` + offsetArg
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]service.BalanceNotifyEmailLog, 0, filter.PageSize)
	for rows.Next() {
		var item service.BalanceNotifyEmailLog
		if err := scanBalanceNotifyEmailLog(rows, &item); err != nil {
			return nil, 0, err
		}
		item.Body = ""
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *balanceNotifyRepository) GetBalanceNotifyEmailLog(ctx context.Context, id int64) (*service.BalanceNotifyEmailLog, error) {
	var item service.BalanceNotifyEmailLog
	err := scanBalanceNotifyEmailLog(r.db.QueryRowContext(ctx, `
		SELECT `+balanceNotifyLogColumns+`
		FROM balance_notify_email_logs
		WHERE id = $1
	`, id), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrBalanceNotifyEmailNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

var _ service.BalanceNotifyStore = (*balanceNotifyRepository)(nil)
