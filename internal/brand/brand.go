// Package brand holds the product name shown to people. Builds override it with
//
//	-ldflags "-X github.com/OpenSlash/tandemesh/internal/brand.Name=<name>"
//
// Only display text follows it. Identifiers that existing installs, platforms
// or users depend on (module path, binary names, TANDEMESH_* variables, data
// directories, HTTP headers, comment markers) stay fixed, so a rename does not
// strand data or break integrations.
package brand

import "strings"

// Name is the display name of the product.
var Name = "Tandemesh"

// BranchPrefix is the prefix for branches created for runs, e.g. "tandemesh/".
func BranchPrefix() string { return Slug() + "/" }

// Command is the slash command people type in task comments, e.g. "/tandemesh".
func Command() string { return "/" + Slug() }

// Slug is Name lowercased to letters, digits and dashes, e.g. "tandemesh".
func Slug() string {
	var b strings.Builder
	for _, r := range strings.ToLower(Name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "tandemesh"
	}
	return b.String()
}
