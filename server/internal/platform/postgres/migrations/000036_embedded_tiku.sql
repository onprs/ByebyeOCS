-- 内嵌题库核心表结构（位于独立 tiku schema，复用主库连接池）。
CREATE SCHEMA IF NOT EXISTS tiku;

-- 上游模型启停覆盖：模型端点与密钥文件位于题库配置文件中，不写入数据库。
CREATE TABLE IF NOT EXISTS tiku.model_overrides (
    model_id text PRIMARY KEY CHECK (length(btrim(model_id)) BETWEEN 1 AND 64),
    disabled boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- 请求幂等记录：request_id 与 Idempotency-Key 双唯一，摘要不同即冲突。
CREATE TABLE IF NOT EXISTS tiku.requests (
    idempotency_key text PRIMARY KEY CHECK (length(idempotency_key) BETWEEN 1 AND 200),
    request_id text NOT NULL UNIQUE CHECK (length(btrim(request_id)) BETWEEN 1 AND 128),
    fingerprint text NOT NULL CHECK (length(fingerprint) = 64),
    state text NOT NULL CHECK (state IN ('pending', 'completed', 'failed', 'unknown', 'expired')),
    response jsonb,
    error_code text,
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    CHECK ((state = 'completed') = (response IS NOT NULL)),
    CHECK ((state IN ('failed', 'unknown')) = (error_code IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS requests_created_at_idx ON tiku.requests (created_at);
CREATE INDEX IF NOT EXISTS requests_completed_created_idx ON tiku.requests (created_at)
    WHERE state = 'completed';
CREATE INDEX IF NOT EXISTS requests_panel_page_idx ON tiku.requests (created_at DESC, request_id DESC);

-- 每次实际查询的事实记录，供面板用量与排查；不保存图片或音频 Base64。
CREATE TABLE IF NOT EXISTS tiku.queries (
    request_id text PRIMARY KEY,
    idempotency_key text,
    offering_id text NOT NULL,
    mode text NOT NULL,
    cache_scope text NOT NULL,
    scope_key_hash text NOT NULL,
    status text NOT NULL,
    answer text,
    cache_hit boolean NOT NULL DEFAULT false,
    cache_entry_id uuid,
    cache_created_at timestamptz,
    usage jsonb NOT NULL,
    latency_ms bigint NOT NULL CHECK (latency_ms >= 0),
    created_at timestamptz NOT NULL,
    completed_at timestamptz
);

CREATE INDEX IF NOT EXISTS queries_created_at_idx ON tiku.queries (created_at DESC);
CREATE INDEX IF NOT EXISTS queries_answer_created_idx ON tiku.queries (created_at)
    WHERE answer IS NOT NULL;
CREATE INDEX IF NOT EXISTS queries_panel_page_idx ON tiku.queries (created_at DESC, request_id DESC);

-- 精确缓存：只保存规范化后的事实与最小证据；失效不删除行。
CREATE TABLE IF NOT EXISTS tiku.cache_entries (
    id uuid PRIMARY KEY,
    cache_key text NOT NULL CHECK (length(cache_key) = 64),
    offering_id text NOT NULL,
    prompt_version text NOT NULL,
    normalization_version text NOT NULL,
    scope text NOT NULL CHECK (scope IN ('user', 'shared')),
    scope_key_hash text NOT NULL,
    question_title text NOT NULL,
    question_options text NOT NULL,
    question_type text NOT NULL,
    images_digest text NOT NULL,
    audios_digest text NOT NULL DEFAULT '',
    audio_digests text[] NOT NULL DEFAULT '{}',
    answer text NOT NULL CHECK (length(btrim(answer)) > 0),
    source_request_id text NOT NULL,
    expires_at timestamptz NOT NULL,
    invalidated_at timestamptz,
    invalidation_reason text,
    invalidated_by text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS cache_entries_lookup_idx ON tiku.cache_entries (offering_id, scope, scope_key_hash, expires_at);
CREATE UNIQUE INDEX IF NOT EXISTS cache_entries_active_key_idx ON tiku.cache_entries (cache_key) WHERE invalidated_at IS NULL;
CREATE INDEX IF NOT EXISTS cache_entries_expired_idx ON tiku.cache_entries (expires_at);
CREATE INDEX IF NOT EXISTS cache_entries_panel_idx ON tiku.cache_entries (created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS tiku.model_calls (
    id uuid PRIMARY KEY,
    request_id text NOT NULL,
    slot text NOT NULL CHECK (slot IN ('answer', 'caption', 'transcribe')),
    model_id text NOT NULL,
    input_tokens bigint CHECK (input_tokens IS NULL OR input_tokens >= 0),
    output_tokens bigint CHECK (output_tokens IS NULL OR output_tokens >= 0),
    total_tokens bigint CHECK (total_tokens IS NULL OR total_tokens >= 0),
    usage_complete boolean NOT NULL,
    status text NOT NULL,
    latency_ms bigint NOT NULL CHECK (latency_ms >= 0),
    error_code text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS model_calls_request_idx ON tiku.model_calls (request_id);
CREATE INDEX IF NOT EXISTS model_calls_created_idx ON tiku.model_calls (created_at);

CREATE TABLE IF NOT EXISTS tiku.model_tests (
    id uuid PRIMARY KEY,
    model_id text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('reachability', 'functional')),
    status text NOT NULL CHECK (status IN ('ok', 'failed')),
    error_code text,
    latency_ms bigint NOT NULL CHECK (latency_ms >= 0),
    cost_confirmed boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS model_tests_model_idx ON tiku.model_tests (model_id, created_at DESC);

-- 题库维护面板的操作审计事实，不保存密码、令牌或模型密钥。
CREATE TABLE IF NOT EXISTS tiku.panel_audit (
    id uuid PRIMARY KEY,
    actor text NOT NULL CHECK (length(actor) BETWEEN 1 AND 64),
    action text NOT NULL CHECK (length(action) BETWEEN 1 AND 64),
    resource_id text NOT NULL CHECK (length(resource_id) <= 128),
    detail jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS panel_audit_created_idx ON tiku.panel_audit (created_at DESC, id DESC);

-- 公开模型条目与只追加的不可变价格版本。
CREATE TABLE IF NOT EXISTS tiku.offerings (
    id uuid PRIMARY KEY,
    public_id text NOT NULL UNIQUE CHECK (public_id ~ '^qm_[0-9a-f]{32}$'),
    display_name text NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 80),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    provider_ref text NOT NULL CHECK (length(btrim(provider_ref)) BETWEEN 1 AND 64),
    capabilities jsonb NOT NULL DEFAULT '["text"]'::jsonb CHECK (jsonb_typeof(capabilities) = 'array'),
    pricing jsonb CHECK (pricing IS NULL OR jsonb_typeof(pricing) = 'object'),
    price_version text NOT NULL DEFAULT '' CHECK (length(price_version) <= 64),
    cache_policy jsonb NOT NULL DEFAULT '{"allow":true,"scope":"user","ttl_days":7}'::jsonb
        CHECK (jsonb_typeof(cache_policy) = 'object'),
    enabled boolean NOT NULL DEFAULT false,
    is_default boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    CHECK (NOT is_default OR enabled)
);

CREATE UNIQUE INDEX IF NOT EXISTS offerings_one_default_idx ON tiku.offerings ((true)) WHERE is_default;
CREATE INDEX IF NOT EXISTS offerings_visible_idx ON tiku.offerings (enabled, sort_order, public_id);
CREATE INDEX IF NOT EXISTS offerings_provider_idx ON tiku.offerings (provider_ref);

CREATE TABLE IF NOT EXISTS tiku.offering_price_versions (
    id uuid PRIMARY KEY,
    offering_id uuid NOT NULL REFERENCES tiku.offerings(id) ON DELETE RESTRICT,
    version text NOT NULL CHECK (length(version) BETWEEN 1 AND 64),
    pricing jsonb NOT NULL CHECK (jsonb_typeof(pricing) = 'object'),
    created_by text NOT NULL CHECK (length(btrim(created_by)) BETWEEN 1 AND 64),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (offering_id, version),
    CHECK ((pricing->>'version' = version) IS TRUE),
    CHECK ((pricing->>'micros_per_minor' = '10000') IS TRUE)
);

CREATE OR REPLACE FUNCTION tiku.protect_offering_price_version() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'offering price versions are immutable';
END;
$$;

DROP TRIGGER IF EXISTS offering_price_versions_immutable ON tiku.offering_price_versions;
CREATE TRIGGER offering_price_versions_immutable
BEFORE UPDATE OR DELETE ON tiku.offering_price_versions
FOR EACH ROW EXECUTE FUNCTION tiku.protect_offering_price_version();

DROP TRIGGER IF EXISTS offering_price_versions_no_truncate ON tiku.offering_price_versions;
CREATE TRIGGER offering_price_versions_no_truncate
BEFORE TRUNCATE ON tiku.offering_price_versions
FOR EACH STATEMENT EXECUTE FUNCTION tiku.protect_offering_price_version();

CREATE TABLE IF NOT EXISTS tiku.offering_model_bindings (
    provider_ref text PRIMARY KEY CHECK (length(btrim(provider_ref)) BETWEEN 1 AND 64),
    offering_id uuid NOT NULL UNIQUE REFERENCES tiku.offerings(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- 按缓存范围隔离的音频逐字转写缓存。
CREATE TABLE IF NOT EXISTS tiku.audio_transcriptions (
    id uuid PRIMARY KEY,
    cache_key text NOT NULL CHECK (length(cache_key) = 64),
    scope text NOT NULL CHECK (scope IN ('user', 'shared')),
    scope_key_hash text NOT NULL,
    audio_digest text NOT NULL CHECK (length(audio_digest) = 64),
    model_id text NOT NULL,
    prompt_version text NOT NULL,
    transcript text NOT NULL CHECK (length(btrim(transcript)) > 0),
    source_request_id text NOT NULL,
    expires_at timestamptz NOT NULL,
    invalidated_at timestamptz,
    invalidation_reason text,
    invalidated_by text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS audio_transcriptions_active_key_idx
    ON tiku.audio_transcriptions (cache_key) WHERE invalidated_at IS NULL;
CREATE INDEX IF NOT EXISTS audio_transcriptions_expired_idx
    ON tiku.audio_transcriptions (expires_at);
CREATE INDEX IF NOT EXISTS audio_transcriptions_audio_idx
    ON tiku.audio_transcriptions (scope, scope_key_hash, audio_digest) WHERE invalidated_at IS NULL;
