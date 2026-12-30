package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestStorageRetention(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	for _, tc := range []struct {
		body string
		code int
		days int
	}{
		{`{"runRetentionDays":90}`, http.StatusOK, 90},
		{`{"runRetentionDays":1}`, http.StatusBadRequest, 90},
		{`{}`, http.StatusBadRequest, 90},
		{`{"runRetentionDays":0}`, http.StatusOK, 0},
	} {
		req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/system/storage", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.code {
			t.Fatalf("%s = %d, want %d", tc.body, resp.StatusCode, tc.code)
		}
		if days, err := st.RunRetentionDays(t.Context()); err != nil || days != tc.days {
			t.Fatalf("after %s: days = %d err=%v, want %d", tc.body, days, err, tc.days)
		}
	}
}
