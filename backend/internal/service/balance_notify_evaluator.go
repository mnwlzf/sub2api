package service

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

// evaluateBalanceReminder is the single decision path for both the immediate
// post-usage check and the periodic reconciliation scan. User preferences and
// recipients are always read from the database, never from an API-key auth
// cache snapshot.
func (s *BalanceNotifyService) evaluateBalanceReminder(ctx context.Context, userID int64, trigger, _ string) {
	s.evaluateBalanceReminderWithPrior(ctx, userID, trigger, nil)
}

func (s *BalanceNotifyService) evaluateBalanceReminderWithPrior(ctx context.Context, userID int64, trigger string, priorBalance *float64) {
	if s == nil || s.balanceNotifyStore == nil || s.balanceNotifyUserReader == nil || userID <= 0 {
		return
	}
	user, err := s.balanceNotifyUserReader.GetByID(ctx, userID)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("balance reminder: load user failed", "user_id", userID, "error", err)
		}
		return
	}
	threshold, rechargeURL, ok := s.resolveUserEffectiveThreshold(ctx, user)
	if !ok {
		return
	}
	// A recharge can raise the balance above the threshold and a fast subsequent
	// deduction can bring it below again before the periodic scanner runs. The
	// committed pre-deduction balance proves that the previous low episode ended,
	// so re-arm the cycle before claiming the new one.
	recovered := (priorBalance != nil && *priorBalance >= threshold) || user.Balance >= threshold
	if recovered {
		if err := s.balanceNotifyStore.ResetBalanceNotifyCycle(ctx, userID); err != nil && ctx.Err() == nil {
			slog.Warn("balance reminder: reset cycle failed", "user_id", userID, "error", err)
			return
		}
		if user.Balance >= threshold {
			return
		}
	}
	if !user.BalanceNotifyEnabled || !user.IsActive() {
		return
	}

	cycleKey, claimed, err := s.balanceNotifyStore.ClaimBalanceNotifyCycle(
		ctx, userID, threshold, newBalanceReminderCycleKey(userID), balanceReminderScanLease,
	)
	if err != nil {
		slog.Error("balance reminder: claim cycle failed", "user_id", userID, "error", err)
		return
	}
	if !claimed {
		return
	}

	recipients := s.collectBalanceNotifyRecipients(user)
	if len(recipients) == 0 {
		slog.Warn("balance reminder: no recipient email", "user_id", userID)
		if err := s.releaseBalanceNotifyCycleClaim(userID, cycleKey); err != nil {
			slog.Warn("balance reminder: release no-recipient claim failed", "user_id", userID, "error", err)
		}
		return
	}

	allDone := true
	for _, recipient := range recipients {
		if ctx.Err() != nil {
			allDone = false
			break
		}
		sent, err := s.deliverBalanceReminder(ctx, user, recipient, threshold, rechargeURL, cycleKey, trigger)
		if err == nil {
			continue
		}
		slog.Warn("balance reminder: delivery failed", "user_id", userID, "to", recipient, "error", err)
		if !sent {
			allDone = false
		}
	}
	if allDone {
		if err := s.markBalanceNotifyCycleSent(userID, cycleKey); err != nil {
			slog.Warn("balance reminder: mark cycle sent failed", "user_id", userID, "error", err)
		}
		return
	}
	if err := s.releaseBalanceNotifyCycleClaim(userID, cycleKey); err != nil {
		slog.Warn("balance reminder: release retry claim failed", "user_id", userID, "error", err)
	}
}

func (s *BalanceNotifyService) markBalanceNotifyCycleSent(userID int64, cycleKey string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.balanceNotifyStore.MarkBalanceNotifyCycleSent(ctx, userID, cycleKey)
}

func (s *BalanceNotifyService) releaseBalanceNotifyCycleClaim(userID int64, cycleKey string) error {
	// Shutdown cancels the scan context. Use a fresh bounded context so a
	// claimed cycle is released immediately instead of waiting for its lease.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.balanceNotifyStore.ReleaseBalanceNotifyCycleClaim(ctx, userID, cycleKey)
}

func balanceThresholdType(user *User) string {
	if user != nil && user.BalanceNotifyThresholdType == thresholdTypePercentage {
		return thresholdTypePercentage
	}
	return thresholdTypeFixed
}

// deliverBalanceReminder sends one recipient and records the attempt. The bool
// reports whether the SMTP server accepted this message.
func (s *BalanceNotifyService) deliverBalanceReminder(
	ctx context.Context,
	user *User,
	recipient string,
	threshold float64,
	rechargeURL string,
	cycleKey string,
	trigger string,
) (bool, error) {
	displayName := firstNonEmpty(user.Username, user.Email)
	siteName := s.getSiteName(ctx)
	var (
		subject string
		body    string
		sendErr error
	)

	if s.notificationEmailService != nil {
		sendCtx, cancel := context.WithTimeout(ctx, emailSendTimeout)
		receipt, err := s.notificationEmailService.SendWithReceipt(sendCtx, NotificationEmailSendInput{
			Event:          NotificationEmailEventBalanceLow,
			RecipientEmail: recipient,
			RecipientName:  displayName,
			UserID:         user.ID,
			SourceType:     "balance_low",
			SourceID:       strconv.FormatInt(user.ID, 10),
			ReminderKey:    cycleKey,
			Variables: map[string]string{
				"current_balance": fmt.Sprintf("%.2f", user.Balance),
				"threshold":       fmt.Sprintf("%.2f", threshold),
				"recharge_url":    rechargeURL,
			},
		})
		cancel()
		if err == nil {
			if receipt.Sent {
				s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusSent, receipt.Subject, receipt.HTML, "")
				return true, nil
			}
			return false, nil
		}
		if !receipt.Sent {
			if !shouldFallbackNotificationEmail(err) {
				if ctx.Err() != nil {
					return false, err
				}
				s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusFailed, receipt.Subject, receipt.HTML, err.Error())
				return false, err
			}
			slog.Warn("balance reminder template unavailable; using built-in body", "user_id", user.ID, "error", err)
		} else {
			// SMTP accepted the message; a failure after that only concerns the
			// notification delivery ledger and must not cause a resend.
			s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusSent, receipt.Subject, receipt.HTML, "")
			return true, nil
		}
	}

	subject = fmt.Sprintf("[%s] 余额不足提醒 / Balance Low Alert", sanitizeEmailHeader(siteName))
	body = s.buildBalanceLowEmailBody(html.EscapeString(displayName), user.Balance, threshold, html.EscapeString(siteName), rechargeURL)
	if s.emailService == nil {
		sendErr = fmt.Errorf("email service is not configured")
		s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusFailed, subject, body, sendErr.Error())
		return false, sendErr
	}
	sendCtx, cancel := context.WithTimeout(ctx, emailSendTimeout)
	sendErr = s.emailService.SendEmail(sendCtx, recipient, subject, body)
	cancel()
	if sendErr != nil {
		if ctx.Err() != nil {
			return false, sendErr
		}
		s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusFailed, subject, body, sendErr.Error())
		return false, sendErr
	}
	s.recordBalanceReminderLog(ctx, user, recipient, threshold, trigger, BalanceNotifyStatusSent, subject, body, "")
	return true, nil
}

func (s *BalanceNotifyService) recordBalanceReminderLog(
	ctx context.Context,
	user *User,
	recipient string,
	threshold float64,
	trigger string,
	status string,
	subject string,
	body string,
	errorMessage string,
) {
	if s.balanceNotifyStore == nil || user == nil {
		return
	}
	record := &BalanceNotifyEmailLog{
		UserID:         &user.ID,
		Username:       user.Username,
		AccountEmail:   user.Email,
		RecipientEmail: recipient,
		Balance:        user.Balance,
		Threshold:      threshold,
		ThresholdType:  balanceThresholdType(user),
		TriggerSource:  trigger,
		Status:         status,
		Subject:        subject,
		Body:           body,
		ErrorMessage:   errorMessage,
	}
	if status == BalanceNotifyStatusSent {
		now := time.Now().UTC()
		record.SentAt = &now
	}
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.balanceNotifyStore.CreateBalanceNotifyEmailLog(logCtx, record); err != nil {
		logger.LegacyPrintf("service.balance_notify", "[BalanceNotify] record email delivery failed: user=%d err=%v", user.ID, err)
	}
}
