-- When a run's streamed output was last merged; 0 means never.
ALTER TABLE runs ADD COLUMN fragments_merged_at_ms INTEGER NOT NULL DEFAULT 0;
