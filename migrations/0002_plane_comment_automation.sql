-- The original standalone migration predates per-binding sync cursors.
CREATE TABLE IF NOT EXISTS binding_sync_cursors (
    connection_id     TEXT NOT NULL,
    binding_id        TEXT NOT NULL,
    cursor_ms         INTEGER NOT NULL DEFAULT 0,
    last_synced_at_ms INTEGER NOT NULL DEFAULT 0,
    last_full_ms      INTEGER NOT NULL DEFAULT 0,
    last_error        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (connection_id, binding_id)
);

ALTER TABLE binding_sync_cursors
ADD COLUMN comment_automation_since_ms INTEGER NOT NULL DEFAULT 0;
