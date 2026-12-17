package remote_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

// taskBase fills what the task profile requires and nothing more.
type taskBase struct{}

func (taskBase) Probe(context.Context, integration.Credential) error { return nil }
func (taskBase) Verify(*http.Request, []byte) error                  { return nil }
func (taskBase) Parse([]byte) (integration.Event, error)             { return integration.Event{}, nil }
func (taskBase) Normalize(integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	return domain.WorkRef{}, domain.Snapshot{}, "", "", nil
}
func (taskBase) Comment(context.Context, domain.WorkRef, integration.Credential, string) (string, error) {
	return "", nil
}
func (taskBase) Transition(context.Context, domain.WorkRef, integration.Credential, string) error {
	return nil
}
func (taskBase) Attach(context.Context, domain.WorkRef, integration.Credential, string, string) error {
	return nil
}
func (taskBase) ListAssigned(context.Context, integration.Credential, integration.ListOptions) ([]integration.WorkItem, error) {
	return nil, nil
}
func (taskBase) ListWorkspaces(context.Context, integration.Credential) ([]integration.CatalogItem, error) {
	return nil, nil
}
func (taskBase) ListProjects(context.Context, integration.Credential, string) ([]integration.CatalogItem, error) {
	return nil, nil
}
func (taskBase) CurrentAccount(context.Context, integration.Credential) (integration.Account, error) {
	return integration.Account{Login: "alice"}, nil
}

// taskFull adds every optional interface the protocol carries and records
// what reached it.
type taskFull struct {
	taskBase
	got  map[string]string
	file []byte
}

func (t *taskFull) VerifyWithSecret(_ *http.Request, _ []byte, secret string) error {
	t.got["secret"] = secret
	return nil
}
func (t *taskFull) HasWebhookSecret() bool { return true }
func (t *taskFull) UnregisterWebhook(_ context.Context, _ integration.Credential, instance, url string) error {
	t.got["unregister"] = instance + " " + url
	return nil
}
func (t *taskFull) ListComments(context.Context, integration.Credential, domain.WorkRef) ([]integration.Comment, error) {
	return []integration.Comment{{ID: "c1", Body: "hi"}}, nil
}
func (t *taskFull) SearchUsers(_ context.Context, _ integration.Credential, query string, limit int) ([]integration.User, error) {
	return []integration.User{{ID: "u1", Login: query}}, nil
}
func (t *taskFull) ListFieldOptions(_ context.Context, _ integration.Credential, instance, project string) (map[string][]string, error) {
	return map[string][]string{"priority": {instance, project}}, nil
}
func (t *taskFull) ListFieldMetadata(_ context.Context, _ integration.Credential, _, issue string) ([]integration.FieldMetadata, error) {
	return []integration.FieldMetadata{{ID: "priority", Name: issue, Required: true}}, nil
}
func (t *taskFull) UpdateFields(_ context.Context, work domain.WorkRef, _ integration.Credential, u integration.FieldUpdate) error {
	t.got["fields"] = work.ID + " " + u.Values["priority"][0] + " " + u.Values["team"][0]
	return nil
}
func (t *taskFull) Assign(_ context.Context, work domain.WorkRef, _ integration.Credential, assignee string) error {
	t.got["assign"] = work.ID + " " + assignee
	return nil
}
func (t *taskFull) SearchIssues(_ context.Context, _ integration.Credential, _, query string, _ int) ([]integration.WorkItem, error) {
	return []integration.WorkItem{{Title: query}}, nil
}
func (t *taskFull) SearchIssuesPage(_ context.Context, _ integration.Credential, _, query string, startAt, _ int) ([]integration.WorkItem, error) {
	return []integration.WorkItem{{Title: query + strings.Repeat("+", startAt)}}, nil
}
func (t *taskFull) ListPullRequests(_ context.Context, _ integration.Credential, repo string) ([]integration.PullRequest, error) {
	return []integration.PullRequest{{Number: 3, Title: repo}}, nil
}
func (t *taskFull) ListCommits(_ context.Context, _ integration.Credential, repo string, _ int) ([]integration.Commit, error) {
	return []integration.Commit{{SHA: "abc", Message: repo}}, nil
}
func (t *taskFull) ListCommitsForRef(_ context.Context, _ integration.Credential, _, ref string, _ int) ([]integration.Commit, error) {
	return []integration.Commit{{SHA: "def", Message: ref}}, nil
}
func (t *taskFull) OpenAttachment(_ context.Context, _ integration.Credential, a integration.Attachment) (io.ReadCloser, string, error) {
	if a.ID == "missing" {
		return nil, "", integration.ErrNotConfigured
	}
	return io.NopCloser(bytes.NewReader(t.file)), "image/png", nil
}

func task(adapter any) *integration.Integration {
	type full interface {
		integration.Prober
		integration.Webhook
		integration.WorkWriter
		integration.Reader
	}
	a := adapter.(full)
	return &integration.Integration{
		Manifest: integration.Manifest{ID: "stubtask", Name: "Stub task", Kind: integration.KindTask, Auth: integration.AuthToken,
			Capabilities: []integration.Capability{integration.CapWebhook, integration.CapComment, integration.CapTransition}},
		Probe: a, Webhook: a, Work: a, Reader: a,
	}
}

func TestOptionalInterfacesAcrossTheWire(t *testing.T) {
	// Larger than one stream chunk, so the attachment arrives in pieces.
	file := bytes.Repeat([]byte("0123456789abcdef"), 40_000)
	stub := &taskFull{got: map[string]string{}, file: file}
	it := conformance.OutOfProcess(t, task(stub))
	ctx, cred := t.Context(), integration.Credential{}
	work := domain.WorkRef{ID: "7"}

	// The core looks for some interfaces on slots other than Reader.
	verifier, ok := integration.As[integration.SecretVerifier](it.Webhook)
	if !ok {
		t.Fatal("SecretVerifier not served")
	}
	if err := verifier.VerifyWithSecret(httptestRequest(), nil, "s3"); err != nil || stub.got["secret"] != "s3" {
		t.Fatalf("verify: %v %q", err, stub.got["secret"])
	}
	configured, ok := integration.As[integration.SecretConfigured](it.Webhook)
	if !ok || !configured.HasWebhookSecret() {
		t.Fatalf("SecretConfigured not served: %v", ok)
	}
	unreg, ok := integration.As[integration.WebhookUnregistrar](it.Work)
	if !ok || unreg.UnregisterWebhook(ctx, cred, "acme/api", "https://h") != nil || stub.got["unregister"] != "acme/api https://h" {
		t.Fatalf("unregister: %v %q", ok, stub.got["unregister"])
	}
	account, ok := integration.As[integration.AccountReader](it.Probe)
	if a, err := account.CurrentAccount(ctx, cred); !ok || err != nil || a.Login != "alice" {
		t.Fatalf("account: %v %v %+v", ok, err, a)
	}

	users, _ := integration.As[integration.UserSearcher](it.Reader)
	if u, err := users.SearchUsers(ctx, cred, "bob", 5); err != nil || len(u) != 1 || u[0].Login != "bob" {
		t.Fatalf("users: %v %+v", err, u)
	}
	comments, _ := integration.As[integration.CommentReader](it.Reader)
	if c, err := comments.ListComments(ctx, cred, work); err != nil || len(c) != 1 || c[0].Body != "hi" {
		t.Fatalf("comments: %v %+v", err, c)
	}
	catalog, _ := integration.As[integration.FieldCatalog](it.Work)
	if o, err := catalog.ListFieldOptions(ctx, cred, "site", "PROJ"); err != nil || strings.Join(o["priority"], ",") != "site,PROJ" {
		t.Fatalf("field options: %v %+v", err, o)
	}
	meta, _ := integration.As[integration.FieldMetadataReader](it.Work)
	if m, err := meta.ListFieldMetadata(ctx, cred, "site", "PROJ-7"); err != nil || len(m) != 1 || m[0].Name != "PROJ-7" || !m[0].Required {
		t.Fatalf("field metadata: %v %+v", err, m)
	}
	fields, _ := integration.As[integration.FieldWriter](it.Work)
	if err := fields.UpdateFields(ctx, work, cred, integration.FieldUpdate{Values: map[string][]string{"priority": {"High"}, "team": {"core"}}}); err != nil || stub.got["fields"] != "7 High core" {
		t.Fatalf("fields: %v %q", err, stub.got["fields"])
	}
	assign, _ := integration.As[integration.AssigneeWriter](it.Work)
	if err := assign.Assign(ctx, work, cred, "u1"); err != nil || stub.got["assign"] != "7 u1" {
		t.Fatalf("assign: %v %q", err, stub.got["assign"])
	}
	imports, _ := integration.As[integration.ImportReader](it.Reader)
	if w, err := imports.SearchIssues(ctx, cred, "site", "project = X", 10); err != nil || w[0].Title != "project = X" {
		t.Fatalf("import: %v %+v", err, w)
	}
	pager, _ := integration.As[integration.ImportPager](it.Reader)
	if w, err := pager.SearchIssuesPage(ctx, cred, "site", "q", 2, 10); err != nil || w[0].Title != "q++" {
		t.Fatalf("import page: %v %+v", err, w)
	}
	prs, _ := integration.As[integration.PullRequestReader](it.Reader)
	if p, err := prs.ListPullRequests(ctx, cred, "acme/api"); err != nil || p[0].Number != 3 || p[0].Title != "acme/api" {
		t.Fatalf("pull requests: %v %+v", err, p)
	}
	commits, _ := integration.As[integration.CommitReader](it.Reader)
	if c, err := commits.ListCommits(ctx, cred, "acme/api", 5); err != nil || c[0].Message != "acme/api" {
		t.Fatalf("commits: %v %+v", err, c)
	}
	forRef, _ := integration.As[integration.CommitReaderForRef](it.Reader)
	if c, err := forRef.ListCommitsForRef(ctx, cred, "acme/api", "main", 5); err != nil || c[0].Message != "main" {
		t.Fatalf("commits for ref: %v %+v", err, c)
	}

	files, _ := integration.As[integration.AttachmentReader](it.Work)
	body, mime, err := files.OpenAttachment(ctx, cred, integration.Attachment{ID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || mime != "image/png" || !bytes.Equal(got, file) {
		t.Fatalf("attachment: %v %q %d bytes, want %d", err, mime, len(got), len(file))
	}
	if _, _, err := files.OpenAttachment(ctx, cred, integration.Attachment{ID: "missing"}); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("attachment error = %v", err)
	}

	features := map[integration.Feature]bool{}
	for _, f := range it.Features() {
		features[f] = true
	}
	for _, f := range []integration.Feature{integration.FeatureImport, integration.FeaturePullRequests, integration.FeatureCommits, integration.FeatureUserSearch, integration.FeatureFieldCatalog, integration.FeatureFieldMetadata} {
		if !features[f] {
			t.Errorf("feature %s missing", f)
		}
	}
}

// A plugin without the optional interfaces must not appear to have them,
// or the UI offers actions that fail.
func TestOptionalInterfacesNotClaimed(t *testing.T) {
	it := conformance.OutOfProcess(t, task(taskBase{}))
	slots := []any{it.Webhook, it.Work, it.Reader, it.Probe}
	for _, v := range slots {
		for name, ok := range map[string]bool{
			"SecretVerifier":      has[integration.SecretVerifier](v),
			"WebhookUnregistrar":  has[integration.WebhookUnregistrar](v),
			"CommentReader":       has[integration.CommentReader](v),
			"UserSearcher":        has[integration.UserSearcher](v),
			"FieldCatalog":        has[integration.FieldCatalog](v),
			"FieldMetadataReader": has[integration.FieldMetadataReader](v),
			"FieldWriter":         has[integration.FieldWriter](v),
			"AssigneeWriter":      has[integration.AssigneeWriter](v),
			"ImportReader":        has[integration.ImportReader](v),
			"ImportPager":         has[integration.ImportPager](v),
			"PullRequestReader":   has[integration.PullRequestReader](v),
			"CommitReader":        has[integration.CommitReader](v),
			"CommitReaderForRef":  has[integration.CommitReaderForRef](v),
			"AttachmentReader":    has[integration.AttachmentReader](v),
		} {
			if ok {
				t.Errorf("%s claimed by a plugin that does not serve it", name)
			}
		}
	}
	if got := it.Features(); len(got) != 2 { // work.list and catalog come with the task profile
		t.Errorf("features = %v", got)
	}
}

func has[T any](v any) bool {
	_, ok := integration.As[T](v)
	return ok
}

func httptestRequest() *http.Request {
	r, _ := http.NewRequest(http.MethodPost, "/hook", nil)
	return r
}

// The core must look up optional interfaces with integration.As; a plain
// type assertion is always true for a plugin's proxy.
func TestCoreUsesAs(t *testing.T) {
	assertion := regexp.MustCompile(`\.\(integration\.[A-Z]\w*\)`)
	root := "../../../internal"
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range assertion.FindAll(raw, -1) {
			t.Errorf("%s: %s; use integration.As", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
