package main

import "testing"

func TestTailnetTarget(t *testing.T) {
	cases := []struct {
		plane, want string
		ok          bool
	}{
		{"http://100.64.0.7", "100.64.0.7:80", true},
		{"http://100.64.0.7:8080/", "100.64.0.7:8080", true},
		{"http://plane.tail1.ts.net", "plane.tail1.ts.net:80", true},
		{"https://plane.tail1.ts.net", "", false},
		{"http://100.64.0.7/tandemesh", "", false},
		{"100.64.0.7", "", false},
	}
	for _, tc := range cases {
		got, err := tailnetTarget(tc.plane)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("tailnetTarget(%q) = %q, %v", tc.plane, got, err)
		}
	}
}
