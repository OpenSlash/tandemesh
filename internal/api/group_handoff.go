package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// handoffAction is the git job that commits what a group left in its
// worktree and pushes the branch, so a member on another machine can
// continue from it.
const handoffAction = "handoff"

// errHandingOff means the member's run waits for the group's work to reach
// the branch; the group steps again once the push is done.
var errHandingOff = errors.New("handing the group's work over")

// handover says where a member's run starts. The group's latest work is in
// the worktree of gr.WorktreeRunID, on that run's machine. A member on the
// same machine works in it; a member whose agent may run anywhere is pinned
// there; a member on another machine waits while that machine pushes the
// branch, then starts from it (base origin/<branch>, the same branch name),
// and its worktree becomes the group's.
type handover struct {
	base, branch string
	pinTo        string
	moves        bool
}

func (s *Server) handOver(ctx context.Context, gr *domain.GroupRun, task *domain.Task, agentID string) (handover, error) {
	if gr.Repo == "" || gr.WorktreeRunID == "" {
		return handover{}, nil
	}
	head, err := s.store.GetRun(ctx, gr.WorktreeRunID)
	if err != nil || head == nil || head.MachineID == "" {
		// Nothing has run yet: the first member makes the worktree.
		return handover{}, err
	}
	target := ""
	if agent, _ := s.store.GetAgent(ctx, agentID); agent != nil {
		target = agent.MachineID
	}
	if target == "" {
		return handover{pinTo: head.MachineID}, nil
	}
	if target == head.MachineID {
		return handover{}, nil
	}
	wt, err := s.store.GetWorktreeByRun(ctx, head.ID)
	if err != nil {
		return handover{}, err
	}
	if wt == nil || wt.Path == "" || wt.Branch == "" {
		// Its machine ran the member without the repository: an agentd that
		// does not prepare worktrees (no -workspace) has nothing to push.
		return handover{}, fmt.Errorf("run %s on machine %s did not prepare the repository, so the group's work cannot move on from it: start that machine's agentd with -workspace", head.ID, head.MachineID)
	}
	if gr.HandoffJobID == "" {
		job, err := s.store.CreateGitJob(ctx, &domain.GitJob{
			WorktreeID: wt.ID,
			MachineID:  head.MachineID,
			Path:       wt.Path,
			Action:     handoffAction,
			Message:    handoffMessage(task.Title, s.agentName(ctx, head.AgentID)),
		})
		if err != nil {
			return handover{}, fmt.Errorf("hand the work over: %w", err)
		}
		gr.HandoffJobID = job.ID
		s.addTeamNote(ctx, task.ID, "Tandemesh", fmt.Sprintf("The next member works on another machine: pushing the work so far to branch %s for it.", wt.Branch))
		return handover{}, errHandingOff
	}
	job, err := s.store.GetGitJob(ctx, gr.HandoffJobID)
	if err != nil || job == nil {
		return handover{}, fmt.Errorf("hand the work over: the push job is gone")
	}
	switch job.Status {
	case "succeeded":
		gr.HandoffJobID = ""
		return handover{base: "origin/" + wt.Branch, branch: wt.Branch, moves: true}, nil
	case "failed":
		gr.HandoffJobID = ""
		return handover{}, fmt.Errorf("the work could not be pushed for a member on another machine: %s", job.Error)
	}
	return handover{}, errHandingOff
}

// machineOf is where an agent runs, or empty when it may run anywhere.
func (s *Server) machineOf(ctx context.Context, agentID string) string {
	if agent, _ := s.store.GetAgent(ctx, agentID); agent != nil {
		return agent.MachineID
	}
	return ""
}

// crossesMachines tells whether this step's parts run away from the
// group's worktree. Such parts go one after another: each starts from the
// branch the part before it pushed, so no two of them change the same work
// apart.
func (s *Server) crossesMachines(ctx context.Context, gr *domain.GroupRun) bool {
	if gr.Repo == "" || gr.WorktreeRunID == "" {
		return false
	}
	head, err := s.store.GetRun(ctx, gr.WorktreeRunID)
	if err != nil || head == nil {
		return false
	}
	parts := 0
	away := false
	for _, a := range gr.Assignments {
		if a.Step != gr.Step {
			continue
		}
		parts++
		if m := s.machineOf(ctx, a.AgentID); m != "" && m != head.MachineID {
			away = true
		}
	}
	return parts > 1 && away
}

// handoffMessage commits a member's part. Its commit stays in the pull
// request, so it reads like the others there: the task, then whose part.
func handoffMessage(title, member string) string {
	msg := strings.TrimSpace(title)
	if member != "" {
		msg += "\n\n" + member + "'s part, continued by the next member on another machine."
	}
	return msg
}

func (s *Server) agentName(ctx context.Context, id string) string {
	if agent, _ := s.store.GetAgent(ctx, id); agent != nil && agent.Name != "" {
		return agent.Name
	}
	return id
}
