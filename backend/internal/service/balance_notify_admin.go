package service

import (
	"context"
	"errors"
)

func (s *BalanceNotifyService) ListBalanceNotifyEmails(ctx context.Context, filter BalanceNotifyEmailFilter) ([]BalanceNotifyEmailLog, int64, error) {
	if s == nil || s.balanceNotifyStore == nil {
		return []BalanceNotifyEmailLog{}, 0, nil
	}
	return s.balanceNotifyStore.ListBalanceNotifyEmailLogs(ctx, filter)
}

func (s *BalanceNotifyService) GetBalanceNotifyEmail(ctx context.Context, id int64) (*BalanceNotifyEmailLog, error) {
	if s == nil || s.balanceNotifyStore == nil {
		return nil, ErrBalanceNotifyEmailNotFound
	}
	if id <= 0 {
		return nil, errors.New("invalid balance notification email id")
	}
	return s.balanceNotifyStore.GetBalanceNotifyEmailLog(ctx, id)
}
