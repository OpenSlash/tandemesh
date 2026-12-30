-- When a run's details were deleted by the retention setting; 0 means never.
ALTER TABLE runs ADD COLUMN details_cleared_at_ms INTEGER NOT NULL DEFAULT 0;

-- Choices about the plane itself, made in its settings.
CREATE TABLE IF NOT EXISTS plane_settings (
    name  TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
