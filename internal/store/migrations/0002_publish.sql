CREATE TABLE publications (
  id TEXT PRIMARY KEY,
  post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  variant_id TEXT NOT NULL,
  account_id TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL,
  asset_id TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','published','pending','handoff','failed')),
  remote_id TEXT NOT NULL DEFAULT '',
  remote_url TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  dry_run INTEGER NOT NULL DEFAULT 0,
  handoff TEXT NOT NULL DEFAULT '',
  job_id TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX publications_by_post ON publications(post_id, created_at);
CREATE INDEX publications_by_variant ON publications(variant_id, created_at);

CREATE TABLE media_links (
  hash TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  hits INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX media_links_by_expiry ON media_links(expires_at);

CREATE TABLE hook_deliveries (
  id TEXT PRIMARY KEY,
  hook_id TEXT NOT NULL,
  direction TEXT NOT NULL CHECK (direction IN ('out','in')),
  event TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','delivered','failed','received','refused')),
  attempts INTEGER NOT NULL DEFAULT 0,
  status_code INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  payload TEXT NOT NULL DEFAULT '',
  dedupe TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  next_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX hook_deliveries_by_hook ON hook_deliveries(hook_id, created_at);
CREATE INDEX hook_deliveries_due ON hook_deliveries(state, next_at);
CREATE UNIQUE INDEX hook_deliveries_dedupe ON hook_deliveries(hook_id, dedupe) WHERE dedupe <> '';

CREATE TABLE oauth_states (
  state TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  verifier TEXT NOT NULL DEFAULT '',
  redirect_uri TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);

ALTER TABLE run_steps ADD COLUMN step_id TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN context TEXT NOT NULL DEFAULT '{}';
