package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// UpdateFields implements integration.FieldWriter.
func (a *Adapter) UpdateFields(ctx context.Context, work domain.WorkRef, cred integration.Credential, update integration.FieldUpdate) error {
	base := strings.TrimRight(work.Instance, "/")
	fields := map[string]any{}

	project := strings.SplitN(work.ID, "-", 2)[0]
	for key, values := range update.Values {
		switch key {
		case "priority":
			if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
				fields["priority"] = nil
				continue
			}
			id, err := a.lookupID(ctx, base+"/rest/api/2/priority", cred, values[0])
			if err != nil {
				return err
			}
			fields["priority"] = map[string]string{"id": id}
		case "components":
			ids := make([]map[string]string, 0, len(values))
			for _, name := range values {
				if strings.TrimSpace(name) == "" {
					continue
				}
				id, err := a.lookupID(ctx, base+"/rest/api/2/project/"+url.PathEscape(project)+"/components", cred, name)
				if err != nil {
					return err
				}
				ids = append(ids, map[string]string{"id": id})
			}
			fields["components"] = ids
		case "fixVersions":
			ids := make([]map[string]string, 0, len(values))
			for _, name := range values {
				if strings.TrimSpace(name) == "" {
					continue
				}
				id, err := a.lookupID(ctx, base+"/rest/api/2/project/"+url.PathEscape(project)+"/versions", cred, name)
				if err != nil {
					return err
				}
				ids = append(ids, map[string]string{"id": id})
			}
			fields["fixVersions"] = ids
		default:
			if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
				fields[key] = nil
				continue
			}
			value := values[0]
			switch strings.ToLower(update.Types[key]) {
			case "number":
				number, err := strconv.ParseFloat(value, 64)
				if err != nil {
					return fmt.Errorf("jira field %s: %w", key, err)
				}
				fields[key] = number
			case "boolean":
				boolean, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("jira field %s: %w", key, err)
				}
				fields[key] = boolean
			case "option", "select":
				fields[key] = map[string]string{"value": value}
			default:
				// Unknown or omitted type: preserve the string; guessing a
				// number would corrupt values such as "001".
				fields[key] = value
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]any{"fields": fields})
	resp, err := a.do(ctx, http.MethodPut, base+"/rest/api/2/issue/"+url.PathEscape(work.ID), cred, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("jira fields: status %d", resp.StatusCode)
	}
	return nil
}

func (a *Adapter) lookupID(ctx context.Context, endpoint string, cred integration.Credential, name string) (string, error) {
	resp, err := a.do(ctx, http.MethodGet, endpoint, cred, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("jira field lookup: status %d", resp.StatusCode)
	}
	var rows []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return "", err
	}
	for _, row := range rows {
		if strings.EqualFold(row.Name, name) {
			return row.ID, nil
		}
	}
	return "", fmt.Errorf("jira field %q not found", name)
}
