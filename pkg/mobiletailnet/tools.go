//go:build tools

package mobiletailnet

// gomobile bind needs golang.org/x/mobile in go.mod; this keeps go mod tidy
// from removing it.
import _ "golang.org/x/mobile/bind"
