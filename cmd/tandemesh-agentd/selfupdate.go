package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/releasesig"
)

// agentdUpgrade is the plane asking this host to replace agentd with the
// release matching the plane.
type agentdUpgrade struct {
	Version    string `json:"version"`
	ReleaseURL string `json:"releaseUrl"`
}

type upgradeResult struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Restart bool   `json:"restart"`
}

var releaseVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,63}$`)

// runUpgrade downloads the release, checks it against the release's
// checksums and puts it in place of the running binary. The caller restarts
// agentd once the plane has the result.
func runUpgrade(ctx context.Context, raw json.RawMessage) (upgradeResult, error) {
	var req agentdUpgrade
	if err := json.Unmarshal(raw, &req); err != nil {
		return upgradeResult{}, fmt.Errorf("decode upgrade: %w", err)
	}
	req.Version = strings.TrimPrefix(req.Version, "v")
	if !releaseVersion.MatchString(req.Version) {
		return upgradeResult{}, fmt.Errorf("invalid version %q", req.Version)
	}
	if u, err := url.Parse(req.ReleaseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return upgradeResult{}, fmt.Errorf("invalid release URL %q", req.ReleaseURL)
	}
	result := upgradeResult{From: version, To: req.Version}
	if req.Version == version {
		return result, nil
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return result, err
	}
	if want, _ := filepath.EvalSymlinks(installedBinary()); exe != want {
		return result, fmt.Errorf("this agentd (%s) was not set up by the installer; update the app that ships it", exe)
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	data, err := fetchVerified(ctx, client, req.ReleaseURL, req.Version, agentdAsset())
	if err != nil {
		return result, err
	}
	if err := replaceBinary(exe, data); err != nil {
		return result, fmt.Errorf("replace agentd: %w", err)
	}
	result.Restart = true
	return result, nil
}

func agentdAsset() string {
	name := "tandemesh-agentd-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// fetchVerified downloads one release asset and returns it only if it
// matches the release's agentd-checksums.txt and that file carries the
// release key's signature: wherever the files came from, only what the
// release pipeline published gets installed.
func fetchVerified(ctx context.Context, c *http.Client, base, version, asset string) ([]byte, error) {
	dir := strings.TrimRight(base, "/") + "/v" + version + "/"
	sums, err := download(ctx, c, dir+releasesig.ChecksumsFile, 1<<20)
	if err != nil {
		return nil, err
	}
	sig, err := download(ctx, c, dir+releasesig.SignatureFile, 4<<10)
	if err != nil {
		return nil, fmt.Errorf("release %s has no checksum signature: %w", version, err)
	}
	if err := releasesig.Verify(version, sums, string(sig)); err != nil {
		return nil, fmt.Errorf("%w; not installing", err)
	}
	want := ""
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset {
			want = strings.ToLower(fields[0])
		}
	}
	if want == "" {
		return nil, fmt.Errorf("release %s lists no checksum for %s", version, asset)
	}
	data, err := download(ctx, c, dir+asset, 256<<20)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("checksum mismatch for %s %s; not installing", asset, version)
	}
	return data, nil
}

func download(ctx context.Context, c *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// replaceBinary swaps in the new agentd next to the old one. Windows cannot
// overwrite a running executable but can rename it out of the way.
func replaceBinary(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := path + ".old"
		_ = os.Remove(old) // left by the previous upgrade, if any
		if err := os.Rename(path, old); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
