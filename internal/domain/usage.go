package domain

// UsageTotals is what a set of runs spent. Agents that do not report their
// usage leave their runs out of ReportedRuns, so that no tokens is not
// mistaken for none spent. InputTokens leaves out what the cache served.
type UsageTotals struct {
	Runs             int `json:"runs"`
	ReportedRuns     int `json:"reportedRuns"`
	InputTokens      int `json:"inputTokens"`
	OutputTokens     int `json:"outputTokens"`
	CacheReadTokens  int `json:"cacheReadTokens"`
	CacheWriteTokens int `json:"cacheWriteTokens"`
}

// Tokens is every token spent, cached ones included.
func (t UsageTotals) Tokens() int {
	return t.InputTokens + t.OutputTokens + t.CacheReadTokens + t.CacheWriteTokens
}

// Add counts other's runs in.
func (t *UsageTotals) Add(other UsageTotals) {
	t.Runs += other.Runs
	t.ReportedRuns += other.ReportedRuns
	t.InputTokens += other.InputTokens
	t.OutputTokens += other.OutputTokens
	t.CacheReadTokens += other.CacheReadTokens
	t.CacheWriteTokens += other.CacheWriteTokens
}

// UsageRow is what one agent spent on one model.
type UsageRow struct {
	AgentID string `json:"agentId"`
	Model   string `json:"model"`
	UsageTotals
}

// UsageTask is what one task's runs spent.
type UsageTask struct {
	TaskID      string `json:"taskId"`
	Title       string `json:"title"`
	WorkspaceID string `json:"workspaceId"`
	UsageTotals
}

// UsagePoint is what one day's runs spent.
type UsagePoint struct {
	Date   string `json:"date"`
	Tokens int    `json:"tokens"`
	Runs   int    `json:"runs"`
}

// UsageSummary is what the runs of a period spent, in all and by agent, by
// task and by day.
type UsageSummary struct {
	UsageTotals
	Items  []UsageRow   `json:"items"`
	Tasks  []UsageTask  `json:"tasks"`
	Points []UsagePoint `json:"points"`
}
