package api

import "strings"

// canonicalEventKind maps the provider actions that reach the core to the
// small vocabulary triggers use. Adapters still keep their raw action in
// Event.Kind (Normalize needs it); this runs where trigger policy is matched.
func canonicalEventKind(provider, kind string) string {
	switch strings.ToLower(provider) {
	case "jira":
		switch kind {
		case "jira:issue_created":
			return "created"
		case "jira:issue_updated":
			return "updated"
		}
	case "linear":
		switch kind {
		case "create":
			return "created"
		case "update":
			return "updated"
		case "remove":
			return "deleted"
		}
	case "gitlab":
		switch kind {
		case "open":
			return "created"
		case "update":
			return "updated"
		case "close":
			return "closed"
		case "reopen":
			return "reopened"
		}
	case "plane":
		switch kind {
		case "create":
			return "created"
		case "update":
			return "updated"
		case "delete":
			return "deleted"
		}
	case "github":
		switch kind {
		case "opened":
			return "created"
		case "edited":
			return "updated"
		}
	case "gitea":
		switch kind {
		case "created":
			return "created"
		case "edited":
			return "updated"
		}
	case "gitee":
		switch kind {
		case "opened":
			return "created"
		case "edited", "status":
			return "updated"
		}
	}
	return kind
}
