package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// usageTasks is how many of the most expensive tasks a summary names.
const usageTasks = 10

// UsageSummary adds up what the runs created in these workspaces over the
// last days, today included, spent. Days are those of the plane's time zone.
func (s *Store) UsageSummary(ctx context.Context, workspaces []string, days int) (*domain.UsageSummary, error) {
	const dayFormat = "2006-01-02"
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day()-days+1, 0, 0, 0, 0, now.Location())
	args := []any{ms(from)}
	rows, err := s.db.QueryContext(ctx, `SELECT r.agent_id, r.model, r.created_at_ms, r.input_tokens, r.output_tokens,
		r.cache_read_tokens, r.cache_write_tokens, COALESCE(t.id, ''), COALESCE(t.title, ''), COALESCE(t.workspace_id, '')
		FROM runs r LEFT JOIN tasks t ON t.id = r.task_id
		WHERE r.created_at_ms >= ? AND `+inClause("r.workspace_id", workspaces, &args), args...)
	if err != nil {
		return nil, fmt.Errorf("usage summary: %w", err)
	}
	defer rows.Close()

	sum := &domain.UsageSummary{Items: []domain.UsageRow{}, Tasks: []domain.UsageTask{}, Points: []domain.UsagePoint{}}
	type agentModel struct{ agent, model string }
	byAgent := map[agentModel]*domain.UsageRow{}
	byTask := map[string]*domain.UsageTask{}
	byDay := map[string]*domain.UsagePoint{}
	for rows.Next() {
		var (
			agentID, model, taskID, title, workspaceID string
			created                                    int64
			run                                        = domain.UsageTotals{Runs: 1}
		)
		if err := rows.Scan(&agentID, &model, &created, &run.InputTokens, &run.OutputTokens,
			&run.CacheReadTokens, &run.CacheWriteTokens, &taskID, &title, &workspaceID); err != nil {
			return nil, err
		}
		if run.Tokens() > 0 {
			run.ReportedRuns = 1
		}
		sum.Add(run)
		key := agentModel{agentID, model}
		if byAgent[key] == nil {
			byAgent[key] = &domain.UsageRow{AgentID: agentID, Model: model}
		}
		byAgent[key].Add(run)
		if taskID != "" {
			if byTask[taskID] == nil {
				byTask[taskID] = &domain.UsageTask{TaskID: taskID, Title: title, WorkspaceID: workspaceID}
			}
			byTask[taskID].Add(run)
		}
		date := time.UnixMilli(created).Format(dayFormat)
		if byDay[date] == nil {
			byDay[date] = &domain.UsagePoint{Date: date}
		}
		byDay[date].Tokens += run.Tokens()
		byDay[date].Runs++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, row := range byAgent {
		sum.Items = append(sum.Items, *row)
	}
	slices.SortFunc(sum.Items, func(a, b domain.UsageRow) int {
		return cmp.Or(b.Tokens()-a.Tokens(), b.Runs-a.Runs, cmp.Compare(a.AgentID+a.Model, b.AgentID+b.Model))
	})
	for _, task := range byTask {
		if task.ReportedRuns > 0 {
			sum.Tasks = append(sum.Tasks, *task)
		}
	}
	slices.SortFunc(sum.Tasks, func(a, b domain.UsageTask) int {
		return cmp.Or(b.Tokens()-a.Tokens(), cmp.Compare(a.TaskID, b.TaskID))
	})
	sum.Tasks = sum.Tasks[:min(len(sum.Tasks), usageTasks)]
	for day := from; !day.After(now); day = day.AddDate(0, 0, 1) {
		point := domain.UsagePoint{Date: day.Format(dayFormat)}
		if spent := byDay[point.Date]; spent != nil {
			point = *spent
		}
		sum.Points = append(sum.Points, point)
	}
	return sum, nil
}
