// Package store 提供内嵌题库的 PostgreSQL 持久化（实现 tiku.Store 接口）。
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tiku "github.com/onprs/ByebyeOCS-Tiku"
)

var _ tiku.Store = (*Store)(nil)

// cleanupTimeout 限制回滚等后台清理；连接异常时不能让请求协程无限等待。
const cleanupTimeout = 5 * time.Second

// rollback 以有界上下文回滚事务，避免连接异常时无限等待。
func rollback(tx pgx.Tx) {
	if tx == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	_ = tx.Rollback(ctx)
}

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func NewUUID() string                        { return tiku.NewUUID() }
func Hash(input string) string               { return tiku.Hash(input) }
func MarshalUsage(value any) ([]byte, error) { return tiku.MarshalUsage(value) }

type RequestRecord = tiku.RequestRecord
type CacheEntry = tiku.CacheEntry
type AudioTranscription = tiku.AudioTranscription
type ModelCall = tiku.ModelCall
type QueryFact = tiku.QueryFact
type ModelTest = tiku.ModelTest

// BeginRequest 尝试占用幂等键。返回 created=false 时同时返回按幂等键或 request_id 找到的已有记录。
func (s *Store) BeginRequest(ctx context.Context, key, requestID, fingerprint string) (created bool, record *RequestRecord, err error) {
	tag, err := s.pool.Exec(ctx, `INSERT INTO tiku.requests (idempotency_key, request_id, fingerprint, state)
		VALUES ($1, $2, $3, 'pending') ON CONFLICT DO NOTHING`, key, requestID, fingerprint)
	if err != nil {
		return false, nil, err
	}
	record, err = s.GetRequest(ctx, key, requestID)
	if err != nil {
		return false, nil, err
	}
	return tag.RowsAffected() == 1, record, nil
}

func (s *Store) GetRequest(ctx context.Context, key, requestID string) (*RequestRecord, error) {
	var r RequestRecord
	err := s.pool.QueryRow(ctx, `SELECT idempotency_key, request_id, fingerprint, state, COALESCE(response, '{}'::jsonb), COALESCE(error_code, ''), created_at
		FROM tiku.requests WHERE idempotency_key = $1 OR request_id = $2
		ORDER BY (idempotency_key = $1) DESC LIMIT 1`, key, requestID).
		Scan(&r.IdempotencyKey, &r.RequestID, &r.Fingerprint, &r.State, &r.Response, &r.ErrorCode, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) FindRequest(ctx context.Context, key, requestID string) (*RequestRecord, error) {
	return s.GetRequest(ctx, key, requestID)
}

// CompleteRequest 保存成功响应（含缓存命中）。
func (s *Store) CompleteRequest(ctx context.Context, key string, response []byte) error {
	_, err := s.pool.Exec(ctx, `UPDATE tiku.requests SET state = 'completed', response = $2, completed_at = now()
		WHERE idempotency_key = $1 AND state = 'pending'`, key, response)
	return err
}

// FailRequest 保存确定性失败，避免同键重试再次产生模型调用。
func (s *Store) FailRequest(ctx context.Context, key, code string) error {
	_, err := s.pool.Exec(ctx, `UPDATE tiku.requests SET state = 'failed', error_code = $2, completed_at = now()
		WHERE idempotency_key = $1 AND state = 'pending'`, key, code)
	return err
}

// MarkUnknown 保存调用结果未知的超时/取消事实；同键不会自动重新调用模型。
func (s *Store) MarkUnknown(ctx context.Context, key, code string) error {
	_, err := s.pool.Exec(ctx, `UPDATE tiku.requests SET state = 'unknown', error_code = $2, completed_at = now()
		WHERE idempotency_key = $1 AND state = 'pending'`, key, code)
	return err
}

// LookupCache 只返回未失效且未过期的精确缓存。
func (s *Store) LookupCache(ctx context.Context, key string, now time.Time) (*CacheEntry, error) {
	var e CacheEntry
	err := s.pool.QueryRow(ctx, `SELECT id::text, cache_key, offering_id, prompt_version, normalization_version, scope, scope_key_hash,
		question_title, question_options, question_type, images_digest, audios_digest, audio_digests, answer, source_request_id, expires_at,
		invalidated_at, COALESCE(invalidation_reason, ''), COALESCE(invalidated_by, ''), created_at
		FROM tiku.cache_entries WHERE cache_key = $1 AND invalidated_at IS NULL AND expires_at > $2`, key, now).
		Scan(&e.ID, &e.CacheKey, &e.OfferingID, &e.PromptVersion, &e.NormalizationVersion, &e.Scope, &e.ScopeKeyHash,
			&e.QuestionTitle, &e.QuestionOptions, &e.QuestionType, &e.ImagesDigest, &e.AudiosDigest, &e.AudioDigests, &e.Answer, &e.SourceRequestID,
			&e.ExpiresAt, &e.InvalidatedAt, &e.InvalidationReason, &e.InvalidatedBy, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// PutCache 写入精确缓存；已有同键有效条目时保留先写入的答案，不静默覆盖。
// 已失效或已过期的条目保留为证据，并允许写入新的有效条目。
func (s *Store) PutCache(ctx context.Context, e CacheEntry) (string, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer rollback(tx)
	cutoff := time.Time{}
	if e.MaxAge > 0 {
		cutoff = time.Now().Add(-e.MaxAge)
	}
	if _, err := tx.Exec(ctx, `UPDATE tiku.cache_entries SET invalidated_at = now(), invalidation_reason = 'expired', invalidated_by = 'system'
		WHERE cache_key = $1 AND invalidated_at IS NULL AND (expires_at <= now() OR created_at <= $2)`, e.CacheKey, cutoff); err != nil {
		return "", false, err
	}
	audioDigests := e.AudioDigests
	if audioDigests == nil {
		audioDigests = []string{}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO tiku.cache_entries
		(id, cache_key, offering_id, prompt_version, normalization_version, scope, scope_key_hash,
		 question_title, question_options, question_type, images_digest, audios_digest, audio_digests, answer, source_request_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (cache_key) WHERE invalidated_at IS NULL DO NOTHING RETURNING id::text`,
		e.ID, e.CacheKey, e.OfferingID, e.PromptVersion, e.NormalizationVersion, e.Scope, e.ScopeKeyHash,
		e.QuestionTitle, e.QuestionOptions, e.QuestionType, e.ImagesDigest, e.AudiosDigest, audioDigests, e.Answer, e.SourceRequestID, e.ExpiresAt).Scan(&id)
	inserted := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		// 已有有效条目：返回其 id 但不把本次答案塞入缓存。
		err = tx.QueryRow(ctx, `SELECT id::text FROM tiku.cache_entries WHERE cache_key = $1 AND invalidated_at IS NULL`, e.CacheKey).Scan(&id)
	}
	if err != nil {
		return "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}
	return id, inserted, nil
}

// LookupAudioTranscription 查询未失效且未过期的音频逐字转写缓存。
func (s *Store) LookupAudioTranscription(ctx context.Context, key string, now time.Time) (*AudioTranscription, error) {
	var item AudioTranscription
	err := s.pool.QueryRow(ctx, `SELECT id::text, cache_key, scope, scope_key_hash, audio_digest, model_id, prompt_version,
		transcript, source_request_id, expires_at, created_at
		FROM tiku.audio_transcriptions
		WHERE cache_key = $1 AND invalidated_at IS NULL AND expires_at > $2`, key, now).
		Scan(&item.ID, &item.CacheKey, &item.Scope, &item.ScopeKeyHash, &item.AudioDigest, &item.ModelID, &item.PromptVersion,
			&item.Transcript, &item.SourceRequestID, &item.ExpiresAt, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// PutAudioTranscription 保存音频逐字转写结果；已有有效同键记录时保持原值。
func (s *Store) PutAudioTranscription(ctx context.Context, item AudioTranscription) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollback(tx)
	cutoff := time.Time{}
	if item.MaxAge > 0 {
		cutoff = time.Now().Add(-item.MaxAge)
	}
	if _, err := tx.Exec(ctx, `UPDATE tiku.audio_transcriptions SET invalidated_at = now(), invalidation_reason = 'expired', invalidated_by = 'system'
		WHERE cache_key = $1 AND invalidated_at IS NULL AND (expires_at <= now() OR created_at <= $2)`, item.CacheKey, cutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tiku.audio_transcriptions
		(id, cache_key, scope, scope_key_hash, audio_digest, model_id, prompt_version, transcript, source_request_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (cache_key) WHERE invalidated_at IS NULL DO NOTHING`,
		item.ID, item.CacheKey, item.Scope, item.ScopeKeyHash, item.AudioDigest, item.ModelID, item.PromptVersion,
		item.Transcript, item.SourceRequestID, item.ExpiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// InvalidateCache 标记缓存失效并保留最小证据，同时联动失效关联的音频转写记录。entryID 或 cacheKey 二选一。
func (s *Store) InvalidateCache(ctx context.Context, entryID, cacheKey, reason, actor string) (string, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer rollback(tx)
	var id, scope, scopeKeyHash string
	var audioDigests []string
	err = tx.QueryRow(ctx, `UPDATE tiku.cache_entries
		SET invalidated_at = now(), invalidation_reason = $3, invalidated_by = $4
		WHERE invalidated_at IS NULL AND (($1 <> '' AND id::text = $1) OR ($2 <> '' AND cache_key = $2))
		RETURNING id::text, scope, scope_key_hash, audio_digests`, entryID, cacheKey, reason, actor).
		Scan(&id, &scope, &scopeKeyHash, &audioDigests)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if len(audioDigests) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE tiku.audio_transcriptions
			SET invalidated_at = now(), invalidation_reason = $4, invalidated_by = $5
			WHERE invalidated_at IS NULL AND scope = $1 AND scope_key_hash = $2 AND audio_digest = ANY($3)`,
			scope, scopeKeyHash, audioDigests, reason, actor); err != nil {
			return "", false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}
	return id, true, nil
}

func (s *Store) ModelDisabled(ctx context.Context, modelID string) (bool, error) {
	var disabled bool
	err := s.pool.QueryRow(ctx, `SELECT disabled FROM tiku.model_overrides WHERE model_id = $1`, modelID).Scan(&disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return disabled, err
}

func (s *Store) SetModelDisabled(ctx context.Context, modelID string, disabled bool) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO tiku.model_overrides (model_id, disabled) VALUES ($1, $2)
		ON CONFLICT (model_id) DO UPDATE SET disabled = EXCLUDED.disabled, updated_at = now()`, modelID, disabled)
	return err
}

func (s *Store) ModelDisabledMap(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT model_id, disabled FROM tiku.model_overrides`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]bool)
	for rows.Next() {
		var id string
		var disabled bool
		if err := rows.Scan(&id, &disabled); err != nil {
			return nil, err
		}
		result[id] = disabled
	}
	return result, rows.Err()
}

func (s *Store) RecordModelCall(ctx context.Context, call ModelCall) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO tiku.model_calls
		(id, request_id, slot, model_id, input_tokens, output_tokens, total_tokens, usage_complete, status, latency_ms, error_code)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''))`,
		call.ID, call.RequestID, call.Slot, call.ModelID, call.InputTokens, call.OutputTokens, call.TotalTokens,
		call.UsageComplete, call.Status, call.LatencyMS, call.ErrorCode)
	return err
}

func (s *Store) RecordQuery(ctx context.Context, q QueryFact) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO tiku.queries
		(request_id, idempotency_key, offering_id, mode, cache_scope, scope_key_hash, status, answer,
		 cache_hit, cache_entry_id, cache_created_at, usage, latency_ms, created_at, completed_at)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (request_id) DO NOTHING`,
		q.RequestID, q.IdempotencyKey, q.OfferingID, q.Mode, q.Scope, q.ScopeKeyHash, q.Status, q.Answer,
		q.CacheHit, q.CacheEntryID, q.CacheCreatedAt, q.Usage, q.LatencyMS, q.CreatedAt, q.CompletedAt)
	return err
}

func (s *Store) RecordModelTest(ctx context.Context, t ModelTest) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO tiku.model_tests
		(id, model_id, kind, status, error_code, latency_ms, cost_confirmed, created_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8)`,
		t.ID, t.ModelID, t.Kind, t.Status, t.ErrorCode, t.LatencyMS, t.CostConfirmed, t.CreatedAt)
	return err
}

// Usage returns aggregate facts for the internal catalogue; no wallet prices live here.
type UsageSummary struct {
	Queries      int64
	CacheHits    int64
	InputTokens  int64
	OutputTokens int64
}

func (s *Store) Usage(ctx context.Context, since time.Time) (UsageSummary, error) {
	var u UsageSummary
	err := s.pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE cache_hit),
		COALESCE(sum((usage->>'input_tokens')::bigint), 0),
		COALESCE(sum((usage->>'output_tokens')::bigint), 0)
		FROM tiku.queries WHERE created_at >= $1`, since).Scan(&u.Queries, &u.CacheHits, &u.InputTokens, &u.OutputTokens)
	return u, err
}
