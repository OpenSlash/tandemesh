package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// prCheckout is where work on a pull request happens. Branch is set only
// when the work may be pushed to the pull request.
type prCheckout struct {
	Repo, Base, Branch string
}

// pullRequestCheckout says what a run on a pull request checks out: its own
// branch while it is open, the branch it was merged into afterwards. A
// fork's branch is not ours to push to, and a closed one's may be gone, so
// those are read from the head the platform keeps.
func pullRequestCheckout(task *domain.Task) (prCheckout, error) {
	c := prCheckout{Repo: pullRequestRepo(task)}
	switch {
	case task.HeadBranch == "":
		return c, fmt.Errorf("the branch of %s is not known yet: it is read within a minute while its repository is bound", task.URL)
	case task.PlatformState == "merged" && task.BaseBranch != "":
		c.Base = "origin/" + task.BaseBranch
	case task.PlatformState == "closed" || task.PlatformState == "merged" || !strings.EqualFold(task.HeadRepo, task.Instance):
		kept := "pull"
		if task.Provider == "gitlab" {
			kept = "merge-requests"
		}
		c.Base = "origin/" + kept + "/" + task.WorkID + "/head"
	default:
		c.Base, c.Branch = "origin/"+task.HeadBranch, task.HeadBranch
	}
	return c, nil
}

// pullRequestRepo is what to clone: the shorthand on github.com, which the
// machine's gh signs in to, or the repository's address elsewhere.
func pullRequestRepo(task *domain.Task) string {
	for _, sep := range []string{"/-/merge_requests/", "/pull/", "/pulls/"} {
		if repo, _, ok := strings.Cut(task.URL, sep); ok && !strings.HasPrefix(repo, "https://github.com/") {
			return repo + ".git"
		}
	}
	return task.Instance
}

// issueRepo is what to clone for an issue whose run names no repository: the
// one it was filed in. Without it the agent would start in an empty folder.
// A workspace with a folder of its own works there instead.
func (s *Server) issueRepo(ctx context.Context, task *domain.Task) string {
	ad, ok := s.integrations.Get(task.Provider)
	if !ok || ad.Manifest.BindingKind != "repo" {
		return ""
	}
	if ws, err := s.store.GetWorkspace(ctx, task.WorkspaceID); err != nil || ws == nil || ws.Workdir != "" {
		return ""
	}
	for _, sep := range []string{"/-/issues/", "/issues/"} {
		if repo, _, ok := strings.Cut(task.URL, sep); ok && !strings.HasPrefix(repo, "https://github.com/") {
			return repo + ".git"
		}
	}
	return task.Instance
}

// pullRequestPushable tells whether a task is a pull request whose branch
// work may be pushed to.
func pullRequestPushable(task *domain.Task) bool {
	if task.WorkType != domain.WorkPullRequest {
		return false
	}
	c, err := pullRequestCheckout(task)
	return err == nil && c.Branch != ""
}

// pullRequestBrief tells an agent what its task is when it is a pull request.
func pullRequestBrief(task *domain.Task) string {
	text := fmt.Sprintf("\n\nThis task is an existing pull request: %s (#%s in %s, head commit %s). Do not open another, and never merge or close it.",
		task.URL, task.WorkID, task.Instance, task.Revision)
	c, err := pullRequestCheckout(task)
	switch {
	case err != nil:
		return text
	case task.PlatformState == "merged":
		text += fmt.Sprintf(" It is merged; your working directory is the branch it went into, %s.", task.BaseBranch)
	case c.Branch == "":
		text += " Your working directory is its code, to read only: it comes from a fork or is closed, so its branch cannot be pushed to. Change no files; report what you find."
	default:
		text += fmt.Sprintf(" Your working directory is its branch, %s. Commit and push changes to that branch, without force, unless told below to leave that to Tandemesh.", c.Branch)
	}
	if task.BaseBranch != "" && task.PlatformState != "merged" {
		text += fmt.Sprintf(" `git diff origin/%s...HEAD` shows what it changes.", task.BaseBranch)
	}
	return text + " When nothing below says what to do with it, review it: whether it is correct and complete, whether its checks pass, and what must change, with file and line; change no files."
}
