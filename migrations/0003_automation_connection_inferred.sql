-- Record whether an automation's connection was inferred from its project
-- binding (and may follow a binding takeover) or explicitly chosen.
ALTER TABLE automations
ADD COLUMN connection_inferred INTEGER NOT NULL DEFAULT 0;
