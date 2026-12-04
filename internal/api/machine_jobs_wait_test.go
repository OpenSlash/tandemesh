package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// A waiting host gets a job queued during its poll right away, not when the
// poll times out.
func TestMachineJobPollWakesOnNewJob(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	token := testMachineToken(t, st, "mch_wait")

	go func() {
		time.Sleep(300 * time.Millisecond)
		resp, err := http.Post(ts.URL+"/api/v1/machines/mch_wait/runtime-checks", "application/json", nil)
		if err == nil {
			resp.Body.Close()
		}
	}()

	start := time.Now()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/agentd/machine-jobs/mch_wait?wait=10", nil)
	req.Header.Set(machineTokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Items []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0].Kind != "runtime-check" {
		t.Fatalf("items = %+v", body.Items)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Fatalf("poll returned after %s, not when the job was queued", waited)
	}
}
