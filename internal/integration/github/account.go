package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// CurrentAccount implements integration.AccountReader. A GitHub App
// installation token has no user and fails here, which is intended: the
// app is not a person.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURLFor(cred)+"/user", nil)
	if err != nil {
		return integration.Account{}, err
	}
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := a.client().Do(req)
	if err != nil {
		return integration.Account{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return integration.Account{}, fmt.Errorf("github: current user: status %d", resp.StatusCode)
	}
	var user struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return integration.Account{}, fmt.Errorf("github: decode current user: %w", err)
	}
	return integration.Account{ID: strconv.FormatInt(user.ID, 10), Login: user.Login, Email: user.Email}, nil
}
