package tailnet

import (
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"testing"
)

func TestDisabledNodeIsOff(t *testing.T) {
	node, err := Start(Config{}, http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil || node != nil {
		t.Fatalf("Start(disabled) = %v, %v", node, err)
	}
	if got := node.Status(t.Context()); got.State != StateOff {
		t.Fatalf("status = %+v", got)
	}
	if err := node.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestURLs(t *testing.T) {
	cases := []struct {
		name  string
		addrs []string
		dns   string
		https bool
		want  []string
	}{
		{"http prefers IPv4, then the name", []string{"100.64.0.7", "fd7a:115c:a1e0::7"}, "plane.tail1.ts.net", false, []string{"http://100.64.0.7", "http://plane.tail1.ts.net"}},
		{"https uses the certificate's name", []string{"100.64.0.7"}, "plane.tail1.ts.net", true, []string{"https://plane.tail1.ts.net"}},
		{"https without a name has no URL", []string{"100.64.0.7"}, "", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := urls(tc.addrs, tc.dns, tc.https); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("urls = %v, want %v", got, tc.want)
			}
		})
	}
}
