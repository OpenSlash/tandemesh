package api

import "context"

// fieldSchemaKeys are the standard field keys a provider owns.
func (s *Server) fieldSchemaKeys(provider string) []string {
	ad, ok := s.integrations.Get(provider)
	if !ok || ad == nil {
		return nil
	}
	keys := make([]string, 0, len(ad.Manifest.FieldSchema))
	for _, field := range ad.Manifest.FieldSchema {
		keys = append(keys, field.Key)
	}
	return keys
}

// syncTaskFields replaces the provider's standard field projection and any
// fields the source returned, preserving locally kept keys such as custom
// fields.
func (s *Server) syncTaskFields(ctx context.Context, taskID, provider string, fields map[string][]string) error {
	return s.store.SyncTaskFields(ctx, taskID, provider, s.fieldSchemaKeys(provider), fields)
}
