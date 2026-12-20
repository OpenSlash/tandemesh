// Package builtin lists the integrations compiled into Tandemesh.
package builtin

import (
	"github.com/OpenSlash/tandemesh/internal/integration/dingtalk"
	"github.com/OpenSlash/tandemesh/internal/integration/discord"
	"github.com/OpenSlash/tandemesh/internal/integration/feishu"
	"github.com/OpenSlash/tandemesh/internal/integration/feishudocs"
	"github.com/OpenSlash/tandemesh/internal/integration/gitea"
	"github.com/OpenSlash/tandemesh/internal/integration/gitee"
	"github.com/OpenSlash/tandemesh/internal/integration/github"
	"github.com/OpenSlash/tandemesh/internal/integration/gitlab"
	"github.com/OpenSlash/tandemesh/internal/integration/jira"
	"github.com/OpenSlash/tandemesh/internal/integration/linear"
	"github.com/OpenSlash/tandemesh/internal/integration/notion"
	"github.com/OpenSlash/tandemesh/internal/integration/outline"
	"github.com/OpenSlash/tandemesh/internal/integration/outlook"
	"github.com/OpenSlash/tandemesh/internal/integration/plane"
	"github.com/OpenSlash/tandemesh/internal/integration/slack"
	"github.com/OpenSlash/tandemesh/internal/integration/teams"
	"github.com/OpenSlash/tandemesh/internal/integration/telegram"
	"github.com/OpenSlash/tandemesh/internal/integration/wecom"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// WebhookSecrets are the operator-configured webhook secrets of the task
// platforms that take one from the environment.
type WebhookSecrets struct {
	GitHub, GitLab, Jira, Linear, Plane string
}

// Registry registers every built-in integration. One that fails Validate
// stops start-up; tests register partial fakes directly instead.
func Registry(secrets WebhookSecrets) (*integration.Registry, error) {
	reg := integration.NewRegistry()
	for _, item := range []*integration.Integration{
		github.New(secrets.GitHub),
		plane.New(secrets.Plane),
		linear.New(secrets.Linear),
		gitlab.New(secrets.GitLab),
		gitea.New(""),
		gitee.New(""),
		jira.New(secrets.Jira),
		feishu.New(),
		feishudocs.New(),
		notion.New(),
		outline.New(),
		outlook.New(),
		slack.New(),
		discord.New(nil),
		telegram.New("", nil),
		teams.New(nil),
		dingtalk.New(nil),
		wecom.New(nil),
	} {
		if err := item.Validate(); err != nil {
			return nil, err
		}
		if err := reg.Register(item); err != nil {
			return nil, err
		}
	}
	return reg, nil
}
