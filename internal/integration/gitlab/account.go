package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// CurrentAccount implements integration.AccountReader.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	resp, err := a.do(ctx, http.MethodGet, a.base(cred)+"/api/v4/user", cred, nil)
	if err != nil {
		return integration.Account{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return integration.Account{}, fmt.Errorf("gitlab: current user: status %d", resp.StatusCode)
	}
	var user struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return integration.Account{}, fmt.Errorf("gitlab: decode current user: %w", err)
	}
	return integration.Account{ID: strconv.Itoa(user.ID), Login: user.Username, Email: user.Email}, nil
}
