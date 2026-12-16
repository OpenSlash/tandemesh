package gitlab

import "testing"

func TestParsePipelineNormalizesEvent(t *testing.T) {
	body := []byte(`{"object_kind":"pipeline","user":{"name":"Alice"},"project":{"path_with_namespace":"acme/api"},"object_attributes":{"id":42,"ref":"ENG-7","status":"failed","url":"https://gitlab.test/pipeline/42","sha":"abc"},"commit":{"message":"ENG-7 fix"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "pipeline" || ev.Pipeline == nil {
		t.Fatalf("event = %+v", ev)
	}
	if ev.Pipeline.Project != "acme/api" || ev.Pipeline.ID != "42" || ev.Pipeline.Ref != "ENG-7" || ev.Pipeline.SHA != "abc" || ev.Pipeline.Status != "failed" {
		t.Fatalf("pipeline = %+v", ev.Pipeline)
	}
}
