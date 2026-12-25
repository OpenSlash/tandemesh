package ports

import (
	"slices"
	"testing"
)

func TestParseNetstatInAnyLanguage(t *testing.T) {
	got := parseNetstat("\r\nAktive Verbindungen\r\n\r\n  TCP    0.0.0.0:135    0.0.0.0:0    ABHÖREN    1120\r\n  TCP    [::1]:5173    [::]:0    LISTENING    88\r\n  TCP    127.0.0.1:5000    127.0.0.1:6000    HERGESTELLT    9\r\n  UDP    0.0.0.0:500    *:*    7\r\n")
	if !slices.Equal(got, []listener{{pid: 1120, port: 135}, {pid: 88, port: 5173}}) {
		t.Fatalf("got %+v", got)
	}
}
