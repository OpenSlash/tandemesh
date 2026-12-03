package api

import (
	"regexp"
	"strings"
)

// New machines install agentd with scripts/install-agentd.sh (or .ps1),
// published with every release. The plane holds neither the script nor the
// binaries: it only tells the Hosts page which release matches it, and the
// page builds a command that passes the plane's address and a join token.

// defaultAgentdReleaseURL is where releases publish agentd and its installer.
const defaultAgentdReleaseURL = "https://github.com/OpenSlash/tandemesh/releases/download"

// devInstallerBase serves the installer to development builds, which have
// no release of their own; they install the newest released agentd.
const devInstallerBase = "https://raw.githubusercontent.com/OpenSlash/tandemesh/main/scripts"

// devVersion matches builds between releases: 0.1.0-dev, 0.1.0-12-gabc1234.
var devVersion = regexp.MustCompile(`(^|-)dev$|-\d+-g[0-9a-f]+$`)

// agentdInstaller is what the Hosts page needs to build the connect command.
type agentdInstaller struct {
	Shell      string `json:"sh"`
	PowerShell string `json:"ps1"`
	// Version is the agentd release matching this plane; empty for a
	// development build, which takes the newest release.
	Version string `json:"version,omitempty"`
	// ReleaseURL is set when releases come from somewhere other than GitHub.
	ReleaseURL string `json:"releaseUrl,omitempty"`
}

func installerFor(releaseBase, version string) agentdInstaller {
	releaseBase = strings.TrimRight(strings.TrimSpace(releaseBase), "/")
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	out := agentdInstaller{}
	if releaseBase != "" && releaseBase != defaultAgentdReleaseURL {
		out.ReleaseURL = releaseBase
	}
	if releaseBase == "" || version == "" || version == "0.0.0" || devVersion.MatchString(version) {
		out.Shell, out.PowerShell = devInstallerBase+"/install-agentd.sh", devInstallerBase+"/install-agentd.ps1"
		return out
	}
	base := releaseBase + "/v" + version
	out.Shell, out.PowerShell, out.Version = base+"/install-agentd.sh", base+"/install-agentd.ps1", version
	return out
}
