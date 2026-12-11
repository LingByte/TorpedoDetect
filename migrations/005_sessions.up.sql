-- Session registry for SessionPool (Chrome Profile metadata; cookies stay on disk).
CREATE TABLE IF NOT EXISTS sessions (
    id              INTEGER PRIMARY KEY,
    created_at      DATETIME,
    updated_at      DATETIME,
    deleted_at      DATETIME,
    create_by       TEXT,
    update_by       TEXT,
    remark          TEXT,
    name            TEXT,
    profile_dir     TEXT NOT NULL,
    enabled         INTEGER NOT NULL DEFAULT 1,
    status          TEXT NOT NULL DEFAULT 'unknown',
    priority        INTEGER NOT NULL DEFAULT 0,
    platform_user_id TEXT,
    nick            TEXT,
    need_verify     INTEGER NOT NULL DEFAULT 0,
    verify_url      TEXT,
    cooldown_until  DATETIME,
    logged_in       INTEGER NOT NULL DEFAULT 0,
    browser_ok      INTEGER NOT NULL DEFAULT 0,
    last_health_at  DATETIME,
    last_error      TEXT,
    last_used_at    DATETIME,
    use_count       INTEGER NOT NULL DEFAULT 0,
    headless_override INTEGER
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_profile_dir ON sessions(profile_dir) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status);
CREATE INDEX IF NOT EXISTS idx_sessions_enabled ON sessions(enabled);
CREATE INDEX IF NOT EXISTS idx_sessions_deleted_at ON sessions(deleted_at);
