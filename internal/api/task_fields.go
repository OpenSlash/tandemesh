package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type taskFieldsRequest struct {
	// Fields is the generic shape: canonical field keys or custom field names,
	// each with its values. An empty list clears the field.
	Fields map[string][]string `json:"fields"`
	// Legacy single-field shape, kept for older clients.
	Priority     string            `json:"priority"`
	Components   []string          `json:"components"`
	FixVersions  []string          `json:"fixVersions"`
	CustomFields map[string]string `json:"customFields"`
}

func cleanFieldValues(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (s *Server) updateTaskFields(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	var req taskFieldsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	binding, _ := s.store.FindBindingForWorkspace(r.Context(), task.WorkspaceID, task.Provider, task.Instance)
	if binding == nil {
		writeErr(w, http.StatusBadRequest, "E_BINDING", "no binding for task instance")
		return
	}
	if binding.Direction == "read" {
		writeErr(w, http.StatusConflict, "E_READ_ONLY", "binding is read-only")
		return
	}
	ad, ok := s.integrations.Get(task.Provider)
	if !ok || ad.Work == nil {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider not registered")
		return
	}
	writer, ok := integration.As[integration.FieldWriter](ad.Work)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not support field updates")
		return
	}
	cred := s.providerCredential(r.Context(), task.Provider, binding.ConnectionID)
	cred = s.accountCredential(r.Context(), task.Provider, binding.AccountID, cred)
	requested := map[string][]string{}
	for key, values := range req.Fields {
		requested[key] = cleanFieldValues(values)
	}
	if len(req.Fields) == 0 {
		if req.Priority != "" {
			requested["priority"] = []string{strings.TrimSpace(req.Priority)}
		}
		if len(req.Components) > 0 {
			requested["components"] = cleanFieldValues(req.Components)
		}
		if len(req.FixVersions) > 0 {
			requested["fixVersions"] = cleanFieldValues(req.FixVersions)
		}
		for name, value := range req.CustomFields {
			requested[name] = cleanFieldValues([]string{value})
		}
	}
	if len(requested) == 0 {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "no fields to update")
		return
	}
	schemaByKey := map[string]integration.FieldSchema{}
	if ad, ok := s.integrations.Get(task.Provider); ok {
		for _, field := range ad.Manifest.FieldSchema {
			schemaByKey[field.Key] = field
		}
	}
	resolved := map[string][]string{}
	resolvedTypes := map[string]string{}
	projected := map[string][]string{}
	custom := map[string][]string{}
	for key, values := range requested {
		if schema, ok := schemaByKey[key]; ok {
			if !schema.Multi && len(values) > 1 {
				writeErr(w, http.StatusBadRequest, "E_FIELDS", key+" accepts only one value")
				return
			}
			resolved[key] = values
			projected[key] = values
		} else {
			custom[key] = values
		}
	}
	if len(custom) > 0 {
		automation := s.automationForTask(r.Context(), task)
		displayByID := map[string]string{}
		idByName := map[string]string{}
		if automation != nil && automation.Writeback != nil {
			if raw, ok := automation.Writeback["customFields"].(string); ok {
				for id, name := range parseCustomFields(raw) {
					displayByID[id] = name
					idByName[name] = id
				}
			}
		}
		metadata, _ := integration.As[integration.FieldMetadataReader](ad.Work)
		var items []integration.FieldMetadata
		if metadata != nil {
			var err error
			items, err = metadata.ListFieldMetadata(r.Context(), cred, task.Instance, task.WorkID)
			if err != nil {
				writeErr(w, http.StatusBadGateway, "E_FIELDS", err.Error())
				return
			}
		}
		metaByID := map[string]integration.FieldMetadata{}
		for _, item := range items {
			metaByID[item.ID] = item
			if displayByID[item.ID] == "" {
				displayByID[item.ID] = item.Name
			}
		}
		for name, values := range custom {
			id := idByName[name]
			if id == "" {
				writeErr(w, http.StatusBadRequest, "E_FIELDS", "unknown custom field: "+name)
				return
			}
			if len(values) > 1 {
				writeErr(w, http.StatusBadRequest, "E_FIELDS", name+" accepts only one value")
				return
			}
			if meta, ok := metaByID[id]; ok {
				if meta.Type != "" {
					resolvedTypes[id] = meta.Type
				}
				value := ""
				if len(values) > 0 {
					value = values[0]
				}
				if value == "" && meta.Required {
					writeErr(w, http.StatusBadRequest, "E_FIELDS", name+" is required")
					return
				}
				if value != "" {
					if meta.Type == "number" {
						if _, err := strconv.ParseFloat(value, 64); err != nil {
							writeErr(w, http.StatusBadRequest, "E_FIELDS", name+" must be a number")
							return
						}
					}
					if len(meta.Allowed) > 0 {
						valid := false
						for _, allowed := range meta.Allowed {
							if allowed == value {
								valid = true
								break
							}
						}
						if !valid {
							writeErr(w, http.StatusBadRequest, "E_FIELDS", name+" must be one of the allowed values")
							return
						}
					}
				}
			}
			display := displayByID[id]
			if display == "" {
				display = name
			}
			resolved[id] = values
			projected[display] = values
		}
	}
	ref := domain.WorkRef{
		Provider: task.Provider, Instance: task.Instance, Type: task.WorkType,
		ID: task.WorkID, URL: task.URL, Revision: task.Revision,
	}
	if err := writer.UpdateFields(r.Context(), ref, cred, integration.FieldUpdate{Values: resolved, Types: resolvedTypes}); err != nil {
		writeErr(w, http.StatusBadGateway, "E_FIELDS", err.Error())
		return
	}
	if err := s.store.MergeTaskFields(r.Context(), task.ID, task.Provider, projected); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_PROJECTION", "fields were updated on the source but the local projection failed: "+err.Error())
		return
	}
	// Keep legacy "prefix:value" labels in step with the structured projection,
	// so a cleared field cannot be restored by a stale derived label.
	if ad, ok := s.integrations.Get(task.Provider); ok {
		items, _ := s.store.ListTaskFields(r.Context(), task.ID)
		projection := map[string][]string{}
		for _, item := range items {
			projection[item.Key] = append(projection[item.Key], item.Value)
		}
		for _, field := range ad.Manifest.FieldSchema {
			if _, changed := projected[field.Key]; changed || len(projection[field.Key]) > 0 || field.LabelPrefix == "" {
				continue
			}
			prefix := strings.ToLower(field.LabelPrefix)
			for _, label := range task.Labels {
				if strings.HasPrefix(strings.ToLower(label), prefix) && len(label) > len(prefix) {
					projection[field.Key] = append(projection[field.Key], label[len(prefix):])
				}
			}
		}
		labels := make([]string, 0, len(task.Labels))
		for _, label := range task.Labels {
			derived := false
			for _, field := range ad.Manifest.FieldSchema {
				if field.LabelPrefix == "" {
					continue
				}
				prefix := strings.ToLower(field.LabelPrefix)
				if strings.HasPrefix(strings.ToLower(label), prefix) {
					derived = true
					break
				}
			}
			if !derived {
				labels = append(labels, label)
			}
		}
		for _, field := range ad.Manifest.FieldSchema {
			if field.LabelPrefix == "" {
				continue
			}
			for _, value := range projection[field.Key] {
				if value != "" {
					labels = append(labels, field.LabelPrefix+value)
				}
			}
		}
		if err := s.store.SetTaskLabels(r.Context(), task.ID, labels); err != nil {
			s.log.Warn("reconcile task labels after field update", "task", task.ID, "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) taskFieldOptions(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	binding, _ := s.store.FindBindingForWorkspace(r.Context(), task.WorkspaceID, task.Provider, task.Instance)
	if binding == nil {
		writeErr(w, http.StatusBadRequest, "E_BINDING", "no binding for task instance")
		return
	}
	ad, ok := s.integrations.Get(task.Provider)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider not registered")
		return
	}
	catalog, ok := integration.As[integration.FieldCatalog](ad.Work)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not expose field options")
		return
	}
	cred := s.providerCredential(r.Context(), task.Provider, binding.ConnectionID)
	cred = s.accountCredential(r.Context(), task.Provider, binding.AccountID, cred)
	project := task.WorkID
	if idx := strings.Index(project, "-"); idx > 0 {
		project = project[:idx]
	}
	options, err := catalog.ListFieldOptions(r.Context(), cred, task.Instance, project)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_FIELDS", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": options})
}

func (s *Server) taskFieldMetadata(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	binding, _ := s.store.FindBindingForWorkspace(r.Context(), task.WorkspaceID, task.Provider, task.Instance)
	if binding == nil {
		writeErr(w, http.StatusBadRequest, "E_BINDING", "no binding for task instance")
		return
	}
	ad, ok := s.integrations.Get(task.Provider)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider not registered")
		return
	}
	reader, ok := integration.As[integration.FieldMetadataReader](ad.Work)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not expose field metadata")
		return
	}
	cred := s.providerCredential(r.Context(), task.Provider, binding.ConnectionID)
	cred = s.accountCredential(r.Context(), task.Provider, binding.AccountID, cred)
	items, err := reader.ListFieldMetadata(r.Context(), cred, task.Instance, task.WorkID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_FIELDS", err.Error())
		return
	}
	names := map[string]string{}
	if automation := s.automationForTask(r.Context(), task); automation != nil && automation.Writeback != nil {
		if raw, ok := automation.Writeback["customFields"].(string); ok {
			for id, name := range parseCustomFields(raw) {
				names[id] = name
			}
		}
	}
	fields := map[string]integration.FieldMetadata{}
	for _, item := range items {
		name := names[item.ID]
		if name == "" {
			name = item.Name
		}
		fields[name] = item
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": fields})
}
