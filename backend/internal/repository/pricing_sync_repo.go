package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type pricingSyncRepository struct{ db *sql.DB }

func scanPricingSyncAlias(scanner interface{ Scan(...any) error }) (*service.PricingSyncAlias, error) {
	var alias service.PricingSyncAlias
	var creator, origin sql.NullInt64
	if err := scanner.Scan(&alias.ID, &alias.Platform, &alias.SourceModel, &alias.ReferenceModel, &alias.Note, &alias.Enabled, &creator, &alias.CreatedAt, &alias.UpdatedAt, &origin); err != nil {
		return nil, err
	}
	alias.CreatedBy, alias.OriginRunID = creator.Int64, origin.Int64
	return &alias, nil
}

const pricingSyncAliasColumns = `id,platform,source_model,reference_model,note,enabled,created_by,created_at,updated_at,origin_run_id`

func pricingAliasWriteError(err error) error {
	if isUniqueViolation(err) {
		return infraerrors.Conflict("PRICING_ALIAS_EXISTS", "该平台已有此模型的映射，请编辑现有记录")
	}
	return err
}

func (r *pricingSyncRepository) ListPricingSyncAliases(ctx context.Context, search, platform string) ([]service.PricingSyncAlias, error) {
	query := `SELECT ` + pricingSyncAliasColumns + ` FROM model_pricing_sync_aliases WHERE ($1='' OR platform=$1) AND ($2='' OR source_model ILIKE '%'||$2||'%' OR reference_model ILIKE '%'||$2||'%' OR note ILIKE '%'||$2||'%') ORDER BY updated_at DESC, id DESC`
	rows, err := r.db.QueryContext(ctx, query, platform, search)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []service.PricingSyncAlias{}
	for rows.Next() {
		item, err := scanPricingSyncAlias(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *item)
	}
	return result, rows.Err()
}

func (r *pricingSyncRepository) GetPricingSyncAlias(ctx context.Context, platform, source string) (*service.PricingSyncAlias, error) {
	item, err := scanPricingSyncAlias(r.db.QueryRowContext(ctx, `SELECT `+pricingSyncAliasColumns+` FROM model_pricing_sync_aliases WHERE platform=$1 AND lower(source_model)=lower($2) AND enabled=TRUE`, strings.ToLower(strings.TrimSpace(platform)), strings.TrimSpace(source)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (r *pricingSyncRepository) CreatePricingSyncAlias(ctx context.Context, alias service.PricingSyncAlias) (*service.PricingSyncAlias, error) {
	item, err := scanPricingSyncAlias(r.db.QueryRowContext(ctx, `INSERT INTO model_pricing_sync_aliases(platform,source_model,reference_model,note,enabled,created_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING `+pricingSyncAliasColumns, alias.Platform, alias.SourceModel, alias.ReferenceModel, alias.Note, alias.Enabled, alias.CreatedBy))
	if err != nil {
		return nil, pricingAliasWriteError(err)
	}
	return item, nil
}

func (r *pricingSyncRepository) UpdatePricingSyncAlias(ctx context.Context, alias service.PricingSyncAlias) (*service.PricingSyncAlias, error) {
	item, err := scanPricingSyncAlias(r.db.QueryRowContext(ctx, `UPDATE model_pricing_sync_aliases SET platform=$1,source_model=$2,reference_model=$3,note=$4,enabled=$5,updated_at=NOW() WHERE id=$6 RETURNING `+pricingSyncAliasColumns, alias.Platform, alias.SourceModel, alias.ReferenceModel, alias.Note, alias.Enabled, alias.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("PRICING_ALIAS_NOT_FOUND", "模型别名不存在")
	}
	if err != nil {
		return nil, pricingAliasWriteError(err)
	}
	return item, nil
}

func (r *pricingSyncRepository) ListPricingSyncReviews(ctx context.Context, runID int64) ([]service.PricingSyncReview, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT run_id,platform,source_model,reference_model,decision,note,reviewed_by,reviewed_at FROM model_pricing_sync_reviews WHERE run_id=$1 ORDER BY reviewed_at DESC`, runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []service.PricingSyncReview{}
	for rows.Next() {
		var item service.PricingSyncReview
		var reviewer sql.NullInt64
		if err := rows.Scan(&item.RunID, &item.Platform, &item.SourceModel, &item.ReferenceModel, &item.Decision, &item.Note, &reviewer, &item.ReviewedAt); err != nil {
			return nil, err
		}
		item.ReviewedBy = reviewer.Int64
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *pricingSyncRepository) ReviewPricingSyncSuggestion(ctx context.Context, review service.PricingSyncReview, alias *service.PricingSyncAlias) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// A review is immutable; duplicate clicks or concurrent reviewers cannot overwrite it.
	_, err = tx.ExecContext(ctx, `INSERT INTO model_pricing_sync_reviews(run_id,platform,source_model,reference_model,decision,note,reviewed_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, review.RunID, review.Platform, review.SourceModel, review.ReferenceModel, review.Decision, review.Note, review.ReviewedBy)
	if isUniqueViolation(err) {
		return infraerrors.Conflict("PRICING_REVIEW_EXISTS", "此记录已审核，请刷新查看结果")
	}
	if err != nil {
		return err
	}
	if alias != nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO model_pricing_sync_aliases(platform,source_model,reference_model,note,enabled,created_by,origin_run_id) VALUES($1,$2,$3,$4,TRUE,$5,$6)`, alias.Platform, alias.SourceModel, alias.ReferenceModel, alias.Note, alias.CreatedBy, alias.OriginRunID)
		if err != nil {
			return pricingAliasWriteError(err)
		}
	}
	return tx.Commit()
}

func (r *pricingSyncRepository) DeletePricingSyncAlias(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM model_pricing_sync_aliases WHERE id=$1`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return infraerrors.NotFound("PRICING_ALIAS_NOT_FOUND", "模型别名不存在")
	}
	return nil
}

func (r *pricingSyncRepository) GetFXRate(ctx context.Context) (*service.PricingSyncFXRate, error) {
	var rate service.PricingSyncFXRate
	err := r.db.QueryRowContext(ctx, `SELECT rate,source,rate_date::text,fetched_at FROM model_pricing_sync_fx_rate WHERE id=1`).Scan(&rate.Rate, &rate.Source, &rate.RateDate, &rate.FetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &rate, err
}

func (r *pricingSyncRepository) SaveFXRate(ctx context.Context, rate service.PricingSyncFXRate) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO model_pricing_sync_fx_rate(id,rate,source,rate_date,fetched_at) VALUES(1,$1,$2,$3,$4) ON CONFLICT(id) DO UPDATE SET rate=EXCLUDED.rate,source=EXCLUDED.source,rate_date=EXCLUDED.rate_date,fetched_at=EXCLUDED.fetched_at`, rate.Rate, rate.Source, rate.RateDate, rate.FetchedAt)
	return err
}

func NewPricingSyncRepository(db *sql.DB) service.PricingSyncRepository {
	return &pricingSyncRepository{db: db}
}

func readPricingSyncConfig(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, lock bool) (service.PricingSyncConfig, error) {
	c := service.DefaultPricingSyncConfig()
	var raw []byte
	var revision int64
	var next *time.Time
	query := `SELECT config,revision,next_run_at FROM model_pricing_sync_config WHERE id=1`
	if lock {
		query += ` FOR UPDATE`
	}
	err := q.QueryRowContext(ctx, query).Scan(&raw, &revision, &next)
	if err != nil {
		return c, err
	}
	// Decode independently from the authoritative columns. Unmarshalling a JSON
	// timestamp into c.NextRunAt reuses its *time.Time and mutates the pointee;
	// saving only a copy of that pointer would still restore the stale JSON time.
	if err = json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	c.Revision = revision
	c.NextRunAt = next
	return c, nil
}

func (r *pricingSyncRepository) GetConfig(ctx context.Context) (service.PricingSyncConfig, error) {
	return readPricingSyncConfig(ctx, r.db, false)
}

func pricingSyncConfigKey(c service.PricingSyncConfig) string {
	// Scope collections are sets. Order and null versus [] must not restart work.
	c.GroupIDs = append([]int64{}, c.GroupIDs...)
	c.Platforms = append([]string{}, c.Platforms...)
	c.LockedModels = append([]string{}, c.LockedModels...)
	slices.Sort(c.GroupIDs)
	slices.Sort(c.Platforms)
	slices.Sort(c.LockedModels)
	c.GroupIDs = slices.Compact(c.GroupIDs)
	c.Platforms = slices.Compact(c.Platforms)
	c.LockedModels = slices.Compact(c.LockedModels)
	raw, _ := json.Marshal(c)
	return string(raw)
}

func (r *pricingSyncRepository) SaveConfig(ctx context.Context, c service.PricingSyncConfig) (service.PricingSyncConfig, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := readPricingSyncConfig(ctx, tx, true)
	if err != nil {
		return c, err
	}
	if current.Revision != c.Revision {
		return c, service.ErrPricingSyncConflict
	}
	// Server-owned scheduling fields cannot be changed by a client. An unchanged
	// save must not interrupt a run or move its schedule.
	c.NextRunAt, c.ScheduleNote, c.ScheduleDeferredAt = current.NextRunAt, current.ScheduleNote, current.ScheduleDeferredAt
	if pricingSyncConfigKey(current) == pricingSyncConfigKey(c) {
		return current, tx.Commit()
	}
	next := time.Now().Add(time.Duration(c.IntervalMinutes) * time.Minute)
	c.Revision++
	c.ScheduleNote, c.ScheduleDeferredAt = "", nil
	c.NextRunAt = nil
	if c.Enabled {
		c.NextRunAt = &next
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return c, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_config SET config=$1,revision=$2,next_run_at=$3,updated_at=NOW() WHERE id=1`, raw, c.Revision, c.NextRunAt)
	if err != nil {
		return c, err
	}
	_, err = tx.ExecContext(ctx, pricingSyncStopSQL, "configuration_changed")
	if err != nil {
		return c, err
	}
	return c, tx.Commit()
}

// DeferNextRun 只推进下次执行时间，不修改 config/revision：重启顺延不应让后台管理页
// 里正在编辑的设置变成过期快照（那样保存会直接 409）。
func (r *pricingSyncRepository) DeferNextRun(ctx context.Context, expected service.PricingSyncConfig, next time.Time) error {
	result, err := r.db.ExecContext(ctx, `UPDATE model_pricing_sync_config SET next_run_at=$1,config=config || jsonb_build_object('schedule_note','restart_deferred','schedule_deferred_at',NOW()),updated_at=NOW() WHERE id=1 AND revision=$2 AND next_run_at IS NOT DISTINCT FROM $3::timestamptz AND (config->>'enabled')::boolean`, next, expected.Revision, expected.NextRunAt)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.ErrPricingSyncConflict
	}
	return err
}

func (r *pricingSyncRepository) StartRun(ctx context.Context, trigger string, preview, scheduled bool, scopes ...*service.PricingSyncScope) (*service.PricingSyncRun, service.PricingSyncConfig, error) {
	c := service.DefaultPricingSyncConfig()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, c, err
	}
	defer func() { _ = tx.Rollback() }()
	c, err = readPricingSyncConfig(ctx, tx, true)
	if err != nil {
		return nil, c, err
	}
	if !preview && !c.Enabled {
		return nil, c, service.ErrPricingSyncDisabled
	}
	if scheduled && trigger != "new_group" && c.NextRunAt != nil && time.Now().Before(*c.NextRunAt) {
		return nil, c, service.ErrPricingSyncBusy
	}
	if trigger == "new_group" && c.ScheduleNote == "manual_stop_deferred" && c.NextRunAt != nil && time.Now().Before(*c.NextRunAt) {
		return nil, c, service.ErrPricingSyncBusy
	}
	// A dead process must not leave a permanent running task. Only the holder of
	// this singleton row may reclaim the expired lease and insert a successor.
	_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET status='interrupted',finished_at=NOW() WHERE status='running' AND heartbeat_at < NOW()-INTERVAL '2 minutes'`)
	if err != nil {
		return nil, c, err
	}
	var busy bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM model_pricing_sync_runs WHERE status='running')`).Scan(&busy)
	if err != nil {
		return nil, c, err
	}
	if busy {
		return nil, c, service.ErrPricingSyncBusy
	}
	run := &service.PricingSyncRun{Trigger: trigger, Preview: preview, Status: "running", StartedAt: time.Now(), HeartbeatAt: time.Now(), Current: "queued", Steps: []service.PricingSyncStep{}, Details: []service.PricingSyncDetail{}}
	scope := service.PricingSyncScopeFromConfig(c)
	if len(scopes) > 0 && scopes[0] != nil {
		scope = *scopes[0]
		run.ScopeOverridden = true
	}
	run.Scope = &scope
	err = tx.QueryRowContext(ctx, `INSERT INTO model_pricing_sync_runs (preview) VALUES($1) RETURNING id,started_at,heartbeat_at`, preview).Scan(&run.ID, &run.StartedAt, &run.HeartbeatAt)
	if err != nil {
		return nil, c, err
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return nil, c, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET result=$1 WHERE id=$2`, raw, run.ID)
	if err != nil {
		return nil, c, err
	}
	if !preview {
		_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_config SET next_run_at=NOW()+$1 * INTERVAL '1 minute',config=config-'schedule_note'-'schedule_deferred_at' WHERE id=1`, c.IntervalMinutes)
		if err != nil {
			return nil, c, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, c, err
	}
	return run, c, nil
}

func (r *pricingSyncRepository) SaveRun(ctx context.Context, run *service.PricingSyncRun) error {
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	result, err := r.db.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET result=$1::jsonb || jsonb_build_object('channel_commits',COALESCE(result->'channel_commits','[]'::jsonb),'range_updates',COALESCE(result->'range_updates','[]'::jsonb)) || jsonb_strip_nulls(jsonb_build_object('stop_requested_at',result->'stop_requested_at','stop_reason',result->'stop_reason')) || CASE WHEN cancel_requested AND $2 IN ('completed','completed_with_warnings') THEN jsonb_build_object('current','cancelled') ELSE '{}'::jsonb END,status=CASE WHEN cancel_requested AND $2 IN ('completed','completed_with_warnings') THEN 'cancelled' ELSE $2 END,finished_at=$3 WHERE id=$4 AND status='running' AND heartbeat_at >= NOW()-INTERVAL '2 minutes'`, raw, run.Status, run.FinishedAt, run.ID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrPricingSyncConflict
	}
	return nil
}

func (r *pricingSyncRepository) Heartbeat(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET heartbeat_at=NOW() WHERE id=$1 AND status='running' AND heartbeat_at >= NOW()-INTERVAL '2 minutes'`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrPricingSyncConflict
	}
	return nil
}

func scanPricingSyncRun(scanner interface{ Scan(...any) error }) (*service.PricingSyncRun, error) {
	var run service.PricingSyncRun
	var raw []byte
	var status string
	var finished *time.Time
	var heartbeat time.Time
	if err := scanner.Scan(&raw, &status, &finished, &heartbeat); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		return nil, err
	}
	// A crash after COMMIT must still expose the transaction's deletions.
	committedRemovals := 0
	for _, commit := range run.ChannelCommits {
		committedRemovals += len(commit.Removed)
		for i := range run.Details {
			d := &run.Details[i]
			for _, removed := range commit.Removed {
				if d.Kind == "model" && d.ChannelID == commit.ChannelID && d.Platform == removed.Platform && d.Model == removed.Model {
					d.Status = "removed"
				}
			}
		}
		for i := range run.Rebuilds {
			if run.Rebuilds[i].ChannelID == commit.ChannelID {
				run.Rebuilds[i].Status = "saved"
			}
		}
	}
	if committedRemovals > run.Removed {
		run.Removed = committedRemovals
	}
	run.Status = status
	run.FinishedAt = finished
	run.HeartbeatAt = heartbeat
	if status == "running" && time.Since(heartbeat) > 2*time.Minute {
		run.Status = "interrupted"
		run.Current = "执行中断，等待重试"
	}
	return &run, nil
}

func (r *pricingSyncRepository) GetRun(ctx context.Context, id int64) (*service.PricingSyncRun, error) {
	run, err := scanPricingSyncRun(r.db.QueryRowContext(ctx, `SELECT result,status,finished_at,heartbeat_at FROM model_pricing_sync_runs WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("PRICING_SYNC_RUN_NOT_FOUND", "执行记录不存在")
	}
	return run, err
}

func (r *pricingSyncRepository) ListRuns(ctx context.Context) ([]service.PricingSyncRun, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT result-'details'-'channel_commits',status,finished_at,heartbeat_at FROM model_pricing_sync_runs ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	runs := []service.PricingSyncRun{}
	for rows.Next() {
		run, err := scanPricingSyncRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	return runs, rows.Err()
}

const pricingSyncStopSQL = `UPDATE model_pricing_sync_runs SET cancel_requested=TRUE,result=result || jsonb_build_object('stop_requested_at',COALESCE(result->'stop_requested_at',to_jsonb(NOW())),'stop_reason',COALESCE(result->>'stop_reason',$1::text)) WHERE status='running'`

func (r *pricingSyncRepository) RequestStop(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Match Apply's config -> run lock order. Once this transaction commits,
	// subsequent writes are fenced and the next scheduled run has breathing room.
	c, err := readPricingSyncConfig(ctx, tx, true)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, pricingSyncStopSQL+` AND id=$2 AND NOT cancel_requested`, "manual_stop", id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 && c.Enabled {
		_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_config SET next_run_at=GREATEST(COALESCE(next_run_at,NOW()),NOW()+$1 * INTERVAL '1 minute'),config=config || jsonb_build_object('schedule_note','manual_stop_deferred','schedule_deferred_at',NOW()),updated_at=NOW() WHERE id=1`, c.IntervalMinutes)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *pricingSyncRepository) ShouldStop(ctx context.Context, id, revision int64, preview bool) (bool, error) {
	var stop bool
	err := r.db.QueryRowContext(ctx, `SELECT r.cancel_requested OR r.status<>'running' OR r.heartbeat_at<NOW()-INTERVAL '2 minutes' OR c.revision<>$2 OR (NOT $3 AND NOT (c.config->>'enabled')::boolean) FROM model_pricing_sync_runs r CROSS JOIN model_pricing_sync_config c WHERE r.id=$1 AND c.id=1`, id, revision, preview).Scan(&stop)
	return stop, err
}

func (r *pricingSyncRepository) Apply(ctx context.Context, plan service.PricingSyncApply) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	c, err := readPricingSyncConfig(ctx, tx, true)
	if err != nil {
		return 0, err
	}
	if !c.Enabled || c.Revision != plan.Revision {
		return 0, service.ErrPricingSyncConflict
	}
	var allowed bool
	var scopeJSON []byte
	err = tx.QueryRowContext(ctx, `SELECT status='running' AND NOT preview AND NOT cancel_requested AND heartbeat_at>=NOW()-INTERVAL '2 minutes',result->'scope' FROM model_pricing_sync_runs WHERE id=$1 FOR UPDATE`, plan.RunID).Scan(&allowed, &scopeJSON)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, service.ErrPricingSyncConflict
	}
	// Fence writes against the scope stored with this run, not today's saved
	// schedule: a manual run may deliberately target different groups/platforms.
	if len(scopeJSON) > 0 && string(scopeJSON) != "null" {
		var scope service.PricingSyncScope
		if err := json.Unmarshal(scopeJSON, &scope); err != nil {
			return 0, err
		}
		c.GroupIDs, c.Platforms = scope.GroupIDs, scope.Platforms
	}
	id := plan.ChannelID
	if id == 0 {
		if !c.AutoCreate {
			return 0, service.ErrPricingSyncConflict
		}
		name := plan.Name
		err = tx.QueryRowContext(ctx, `INSERT INTO channels(name,description,status,billing_model_source,restrict_models) VALUES($1,'由模型与定价同步任务创建','active','channel_mapped',TRUE) RETURNING id`, name).Scan(&id)
		if err != nil {
			return 0, err
		}
		if err = setGroupIDsTx(ctx, tx, id, plan.GroupIDs); err != nil {
			return 0, err
		}
	} else {
		var updated time.Time
		var status string
		err = tx.QueryRowContext(ctx, `SELECT updated_at,status FROM channels WHERE id=$1 FOR UPDATE`, id).Scan(&updated, &status)
		if err != nil {
			return 0, err
		}
		if !updated.Equal(plan.ExpectedUpdatedAt) || status != service.StatusActive {
			return 0, service.ErrPricingSyncConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE channels SET restrict_models=TRUE,updated_at=NOW() WHERE id=$1`, id)
		if err != nil {
			return 0, err
		}
	}

	rows, err := tx.QueryContext(ctx, `SELECT id,platform FROM groups WHERE id=ANY($1) AND status='active' AND deleted_at IS NULL FOR SHARE`, pq.Array(plan.GroupIDs))
	if err != nil {
		return 0, err
	}
	count := 0
	for rows.Next() {
		var groupID int64
		var platform string
		if err := rows.Scan(&groupID, &platform); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if len(c.GroupIDs) > 0 {
			inScope := false
			for _, selected := range c.GroupIDs {
				if selected == groupID {
					inScope = true
					break
				}
			}
			if !inScope {
				_ = rows.Close()
				return 0, service.ErrPricingSyncConflict
			}
		}
		if len(c.Platforms) > 0 {
			inScope := false
			for _, selected := range c.Platforms {
				if strings.EqualFold(selected, service.NormalizeGroupPlatform(platform)) {
					inScope = true
					break
				}
			}
			if !inScope {
				_ = rows.Close()
				return 0, service.ErrPricingSyncConflict
			}
		}
		count++
	}
	scanErr := rows.Err()
	_ = rows.Close()
	if scanErr != nil {
		return 0, scanErr
	}
	if count != len(plan.GroupIDs) || count == 0 {
		return 0, service.ErrPricingSyncConflict
	}
	var sameGroups bool
	err = tx.QueryRowContext(ctx, `SELECT ARRAY(SELECT group_id FROM channel_groups WHERE channel_id=$1 ORDER BY group_id)=ARRAY(SELECT unnest($2::bigint[]) ORDER BY 1)`, id, pq.Array(plan.GroupIDs)).Scan(&sameGroups)
	if err != nil {
		return 0, err
	}
	if !sameGroups {
		return 0, service.ErrPricingSyncConflict
	}
	if len(plan.RemovedModels) > 0 {
		if err = checkPricingSyncRemovalSnapshot(ctx, tx, plan); err != nil {
			return 0, err
		}
	}

	if len(plan.Pricing) == 0 {
		return 0, fmt.Errorf("cannot publish an empty model price list")
	}
	if err = replaceModelPricingTx(ctx, tx, id, plan.Pricing); err != nil {
		return 0, err
	}
	for _, managed := range plan.ManagedModels {
		_, err = tx.ExecContext(ctx, `INSERT INTO model_pricing_sync_managed_models(channel_id,platform,model,price_model,source,price_fingerprint,updated_at) VALUES($1,$2,$3,$4,$5,$6,NOW()) ON CONFLICT(channel_id,platform,model) DO UPDATE SET price_model=EXCLUDED.price_model,source=EXCLUDED.source,price_fingerprint=EXCLUDED.price_fingerprint,updated_at=NOW()`, id, managed.Platform, managed.Model, managed.PriceModel, managed.Source, managed.Fingerprint)
		if err != nil {
			return 0, err
		}
	}
	if len(plan.RemovedModels) > 0 {
		if err = recordPricingSyncRemoval(ctx, tx, id, plan); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *pricingSyncRepository) ManagedModels(ctx context.Context, channelID int64) (map[string]service.PricingSyncManagedModel, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT platform,model,price_model,source,price_fingerprint FROM model_pricing_sync_managed_models WHERE channel_id=$1`, channelID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := map[string]service.PricingSyncManagedModel{}
	for rows.Next() {
		var model service.PricingSyncManagedModel
		if err := rows.Scan(&model.Platform, &model.Model, &model.PriceModel, &model.Source, &model.Fingerprint); err != nil {
			return nil, err
		}
		result[model.Platform+"\x00"+model.Model] = model
	}
	return result, rows.Err()
}

func (r *pricingSyncRepository) GetAccountSnapshot(ctx context.Context, id int64, identity string) (*service.PricingSyncAccountSnapshot, error) {
	snapshot := &service.PricingSyncAccountSnapshot{AccountID: id, Identity: identity}
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT models,synced_at FROM model_pricing_sync_account_snapshots WHERE account_id=$1 AND identity_hash=$2`, id, identity).Scan(&raw, &snapshot.SyncedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &snapshot.Models); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (r *pricingSyncRepository) SaveAccountSnapshot(ctx context.Context, snapshot service.PricingSyncAccountSnapshot) error {
	raw, err := json.Marshal(snapshot.Models)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO model_pricing_sync_account_snapshots(account_id,identity_hash,models,synced_at) VALUES($1,$2,$3,$4) ON CONFLICT(account_id) DO UPDATE SET identity_hash=EXCLUDED.identity_hash,models=EXCLUDED.models,synced_at=EXCLUDED.synced_at`, snapshot.AccountID, snapshot.Identity, raw, snapshot.SyncedAt)
	return err
}
