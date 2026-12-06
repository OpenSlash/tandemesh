package linear

import (
	"context"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// authorization formats a token for Linear's API: personal API keys go as
// they are, OAuth access tokens as bearer tokens.
func authorization(token string) string {
	if strings.HasPrefix(token, "lin_api_") {
		return token
	}
	return "Bearer " + token
}

// CurrentAccount implements integration.AccountReader.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	var out struct {
		Viewer struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"viewer"`
	}
	if err := a.graphql(ctx, cred, `query { viewer { id name email } }`, nil, &out); err != nil {
		return integration.Account{}, fmt.Errorf("linear: current user: %w", err)
	}
	return integration.Account{ID: out.Viewer.ID, Login: out.Viewer.Name, Email: out.Viewer.Email}, nil
}
