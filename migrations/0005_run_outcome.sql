-- What a task run's agent said came of it (done, skipped, handed_back), and
-- why. Empty means it said nothing, which counts as done.
ALTER TABLE runs ADD COLUMN outcome TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN outcome_reason TEXT NOT NULL DEFAULT '';
