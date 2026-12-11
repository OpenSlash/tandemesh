package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"changeme/updatesig"
)

// version is set at build time with -ldflags -X. A plain `go build` reports
// "dev" and never checks for updates on its own.
var version = "dev"

// productName is the display name; release builds set it with
// -X main.productName=<name> from TANDEMESH_PRODUCT_NAME.
var productName = "Tandemesh"

// updatePublicKey verifies release manifests. The matching private key lives
// only in the release pipeline's TANDEMESH_UPDATE_KEY secret.
var updatePublicKey = "VVIEPM9Lw1JOnvNcOkeRRUNMWefUDBQKaCrkg3UVzYU="

// Releases are published on GitHub. The latest/download path always resolves
// to the newest non-prerelease, so prereleases reach only those who run one,
// and plain downloads and the feed avoid the API's rate limit.
var (
	releaseBase = "https://github.com/OpenSlash/tandemesh/releases"
	releaseTag  = regexp.MustCompile(`/releases/tag/(v[0-9][0-9A-Za-z.-]*)"`)
)

const updateInterval = 6 * time.Hour

type updateManifest = updatesig.Manifest

// updateManifestURL returns where to look for updates, or "" when this build
// cannot update itself. TANDEMESH_UPDATE_URL points at a mirror or a test feed.
func updateManifestURL() string {
	if url := strings.TrimSpace(os.Getenv("TANDEMESH_UPDATE_URL")); url != "" {
		return url
	}
	if version == "dev" || strings.HasSuffix(version, "-dev") || !selfUpdateSupported {
		return ""
	}
	return releaseBase + "/latest/download/" + manifestName()
}

func manifestName() string {
	return "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
}

// findUpdate looks for a release newer than this build. Someone running a
// prerelease is offered the next one too, which "latest" never names.
func findUpdate(ctx context.Context) (*updateManifest, error) {
	url := updateManifestURL()
	if os.Getenv("TANDEMESH_UPDATE_URL") != "" || prerelease(version) == "" {
		return fetchUpdate(ctx, url)
	}
	feed, err := get(ctx, releaseBase+".atom")
	if err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	var tags []string
	for _, match := range releaseTag.FindAllStringSubmatch(string(feed), -1) {
		if compareVersions(match[1], version) > 0 {
			tags = append(tags, match[1])
		}
	}
	// Newest by version: GitHub orders by date, and a tag can be moved. One
	// without a manifest is not published yet, or not for this platform.
	slices.SortFunc(tags, func(a, b string) int { return compareVersions(b, a) })
	for _, tag := range tags {
		manifest, err := fetchUpdate(ctx, releaseBase+"/download/"+tag+"/"+manifestName())
		if manifest != nil || err != nil {
			return manifest, err
		}
	}
	return nil, nil
}

// describeSuffix matches what git describe appends between tags
// (0.1.0-12-gabc1234): such a build comes after its tag, not before it.
var describeSuffix = regexp.MustCompile(`-\d+-g[0-9a-f]+$`)

// prerelease returns the rc.1 of 0.2.0-rc.1, or "" for a release.
func prerelease(v string) string {
	_, pre, _ := strings.Cut(describeSuffix.ReplaceAllString(v, ""), "-")
	return pre
}

// compareVersions orders x.y.z versions. A prerelease such as 0.2.0-rc.1
// sorts before 0.2.0, so release candidate users are offered the release.
func compareVersions(a, b string) int {
	core := func(v string) string { return strings.SplitN(strings.TrimPrefix(v, "v"), "-", 2)[0] }
	if c := compareDotted(core(a), core(b)); c != 0 {
		return c
	}
	preA, preB := prerelease(a), prerelease(b)
	switch {
	case preA == preB:
		return 0
	case preA == "":
		return 1
	case preB == "":
		return -1
	}
	return compareDotted(preA, preB)
}

// compareDotted compares dot-separated parts, numbers by value: rc.9 comes
// before rc.10.
func compareDotted(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, errX := strconv.Atoi(pa[i])
		y, errY := strconv.Atoi(pb[i])
		c := strings.Compare(pa[i], pb[i])
		if errX == nil && errY == nil {
			c = cmp.Compare(x, y)
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(pa), len(pb))
}

// get downloads a small file; nil without an error when there is none.
func get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func fetchUpdate(ctx context.Context, url string) (*updateManifest, error) {
	raw, err := get(ctx, url)
	if err != nil || raw == nil {
		// Without one, no release carries a manifest for this platform yet.
		return nil, err
	}
	var manifest updateManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("decode update manifest: %w", err)
	}
	if err := updatesig.Verify(manifest, updatePublicKey); err != nil {
		return nil, err
	}
	if compareVersions(manifest.Version, version) <= 0 {
		return nil, nil
	}
	return &manifest, nil
}

// downloadStall is how long a download may go without receiving anything.
var downloadStall = time.Minute

var errDownloadStalled = errors.New("the download stalled; check the network and try again")

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// downloadUpdate saves the package into a fresh temporary directory and
// rejects it unless its SHA-256 matches the manifest.
// It reports the bytes received so far and in all, the latter -1 when the
// server does not say. A download that stalls fails instead of hanging.
func downloadUpdate(ctx context.Context, manifest *updateManifest, progress func(received, total int64)) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stall := time.AfterFunc(downloadStall, func() { cancel(errDownloadStalled) })
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifest.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", cmp.Or(context.Cause(ctx), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: %s", resp.Status)
	}
	dir, err := os.MkdirTemp("", "tandemesh-update-")
	if err != nil {
		return "", err
	}
	name := path.Base(req.URL.Path)
	if name == "" || name == "." || name == "/" {
		name = "update"
	}
	target := filepath.Join(dir, name)
	file, err := os.Create(target)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	var received int64
	count := writerFunc(func(p []byte) (int, error) {
		stall.Reset(downloadStall)
		received += int64(len(p))
		progress(received, resp.ContentLength)
		return len(p), nil
	})
	if _, err := io.Copy(io.MultiWriter(file, hash, count), resp.Body); err != nil {
		file.Close()
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("download: %w", cmp.Or(context.Cause(ctx), err))
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if sum := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(sum, manifest.SHA256) {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("checksum mismatch")
	}
	return target, nil
}

var updateChecking atomic.Bool

// checkForUpdates asks the user to update when a newer release exists. A
// manual check also reports "up to date" and errors; a background check
// stays quiet about both.
func checkForUpdates(app *application.App, window application.Window, updates *updateController, manual bool) {
	if !updateChecking.CompareAndSwap(false, true) {
		return
	}
	defer updateChecking.Store(false)
	if updateManifestURL() == "" {
		if manual {
			app.Dialog.Info().SetTitle(productName + " " + version).SetMessage("This build does not update itself.").Show()
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	manifest, err := findUpdate(ctx)
	if err != nil {
		log.Printf("update check: %v", err)
		if manual {
			app.Dialog.Error().SetTitle("Update check failed").SetMessage(err.Error()).Show()
		}
		return
	}
	if manifest == nil {
		if manual {
			app.Dialog.Info().SetTitle(productName + " " + version).SetMessage("You are on the latest version.").Show()
		}
		return
	}
	message := "Version " + manifest.Version + " is available. You have " + version + "."
	if notes := strings.TrimSpace(manifest.Notes); notes != "" {
		message += "\n\n" + notes
	}
	question := app.Dialog.Question().SetTitle("Update " + productName).SetMessage(message)
	question.AddButton("Update and restart").OnClick(func() {
		updates.start(manifest)
		// The window shows how far the download is.
		window.Show()
		window.Focus()
	})
	question.AddButton("Later")
	question.Show()
}

// runUpdateChecks checks shortly after launch and then every updateInterval.
func runUpdateChecks(app *application.App, window application.Window, updates *updateController) {
	time.Sleep(10 * time.Second)
	for {
		checkForUpdates(app, window, updates, false)
		time.Sleep(updateInterval)
	}
}
