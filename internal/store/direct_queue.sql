CREATE TABLE IF NOT EXISTS direct_queue (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    conversation_id TEXT NOT NULL REFERENCES agent_conversations(id) ON DELETE CASCADE,
    message_id TEXT NOT NULL,
    body TEXT NOT NULL,
    state TEXT NOT NULL,
    UNIQUE (conversation_id, message_id)
);
CREATE INDEX IF NOT EXISTS direct_queue_active ON direct_queue(conversation_id, seq)
    WHERE state NOT IN ('done', 'cancelled');
