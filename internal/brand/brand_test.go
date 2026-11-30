package brand

import "testing"

func TestBranchPrefix(t *testing.T) {
	defer func(old string) { Name = old }(Name)
	for name, want := range map[string]string{"Tandemesh": "tandemesh/", "TandeMesh": "tandemesh/", "Tande": "tande/", "Tande Mesh!": "tandemesh/", "中文": "tandemesh/"} {
		Name = name
		if got := BranchPrefix(); got != want {
			t.Errorf("BranchPrefix(%q) = %q, want %q", name, got, want)
		}
		if got, want := Command(), "/"+want[:len(want)-1]; got != want {
			t.Errorf("Command(%q) = %q, want %q", name, got, want)
		}
	}
}
