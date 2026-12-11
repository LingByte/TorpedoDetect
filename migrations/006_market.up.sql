-- Market / merchant-follow domain (SQLite-oriented; GORM AutoMigrate is source of truth in dev).

CREATE TABLE IF NOT EXISTS merchants (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    seller_id TEXT NOT NULL,
    nick TEXT,
    avatar TEXT,
    location TEXT,
    intro TEXT,
    item_count INTEGER DEFAULT 0,
    sold_count INTEGER DEFAULT 0,
    fans INTEGER DEFAULT 0,
    following INTEGER DEFAULT 0,
    credit_text TEXT,
    has_shop INTEGER DEFAULT 0,
    profile_url TEXT,
    last_sync_at DATETIME
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_merchants_seller ON merchants(seller_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS merchant_follows (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    merchant_id INTEGER NOT NULL,
    seller_id TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    interval_sec INTEGER NOT NULL DEFAULT 3600,
    note TEXT,
    last_scan_at DATETIME,
    next_scan_at DATETIME,
    pending INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_merchant_follows_seller ON merchant_follows(seller_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS listings (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    item_id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT,
    price REAL NOT NULL,
    original_price REAL DEFAULT 0,
    want_count INTEGER NOT NULL DEFAULT 0,
    browse_count INTEGER NOT NULL DEFAULT 0,
    collect_count INTEGER NOT NULL DEFAULT 0,
    heat REAL NOT NULL DEFAULT 0,
    location TEXT,
    seller_nick TEXT,
    seller_id TEXT,
    image_url TEXT,
    image_urls TEXT,
    item_url TEXT,
    category TEXT,
    condition_label TEXT,
    keyword TEXT,
    status TEXT NOT NULL DEFAULT 'active',
    miss_streak INTEGER NOT NULL DEFAULT 0,
    published_at DATETIME,
    last_seen_at DATETIME,
    first_seen_at DATETIME,
    detail_fetched_at DATETIME
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_listings_item ON listings(item_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS snapshots (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    listing_id INTEGER NOT NULL,
    item_id TEXT NOT NULL,
    price REAL NOT NULL,
    want_count INTEGER NOT NULL,
    heat REAL NOT NULL,
    scan_run_id INTEGER
);

CREATE TABLE IF NOT EXISTS watches (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    name TEXT NOT NULL,
    keyword TEXT NOT NULL,
    pages INTEGER NOT NULL DEFAULT 2,
    min_price REAL,
    max_price REAL,
    interval_sec INTEGER NOT NULL DEFAULT 300,
    status INTEGER NOT NULL DEFAULT 1,
    last_scanned_at DATETIME,
    next_scan_at DATETIME
);

CREATE TABLE IF NOT EXISTS scan_runs (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    kind TEXT NOT NULL DEFAULT 'merchant',
    watch_id INTEGER DEFAULT 0,
    follow_id INTEGER DEFAULT 0,
    seller_id TEXT,
    keyword TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    fetched INTEGER NOT NULL DEFAULT 0,
    created_count INTEGER NOT NULL DEFAULT 0,
    updated_count INTEGER NOT NULL DEFAULT 0,
    error_message TEXT,
    started_at DATETIME,
    finished_at DATETIME
);

CREATE TABLE IF NOT EXISTS lexicon_terms (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    term TEXT NOT NULL,
    count INTEGER NOT NULL DEFAULT 1,
    source TEXT DEFAULT 'title_ngram',
    last_seen_at DATETIME,
    probe_ok INTEGER NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_lexicon_terms_term ON lexicon_terms(term) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS opportunity_briefs (
    id INTEGER PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    create_by TEXT,
    update_by TEXT,
    remark TEXT,
    scope TEXT,
    enabled INTEGER NOT NULL DEFAULT 1,
    summary TEXT,
    hot_themes TEXT,
    recommended_bands TEXT,
    risks TEXT,
    actions TEXT,
    risk_tags TEXT,
    model TEXT,
    note TEXT,
    generated_at DATETIME,
    report_json TEXT
);
