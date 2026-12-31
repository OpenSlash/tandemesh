-- A chat with a group's lead names the group run it is about, so the chat
-- follows that run and is never reused for the lead's own task runs.
ALTER TABLE agent_sessions ADD COLUMN group_run_id TEXT NOT NULL DEFAULT '';
