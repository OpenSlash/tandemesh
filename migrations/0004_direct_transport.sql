-- Empty values preserve the implicit transport used by legacy conversations.
ALTER TABLE agent_conversations ADD COLUMN transport TEXT NOT NULL DEFAULT '';
