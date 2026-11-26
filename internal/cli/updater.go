package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kardianos/service"
)

// ReleaseAsset represents an asset attached to a GitHub release
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// GitHubRelease represents release metadata from the GitHub Releases API
type GitHubRelease struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	PublishedAt time.Time      `json:"published_at"`
	Body        string         `json:"body"`
	Assets      []ReleaseAsset `json:"assets"`
}

func (c *CLI) runUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(c.Err)

	checkOnly := fs.Bool("check", false, "Check for available updates without applying")
	targetVersion := fs.String("version", "", "Target specific release version tag (e.g. v1.3.0)")
	repo := fs.String("repo", "rajesh/search_engine_go", "GitHub owner/repo for release downloads")
	force := fs.Bool("force", false, "Force download and apply even if version matches current")

	if err := fs.Parse(args); err != nil {
		return err
	}

	fmt.Fprintf(c.Out, "Checking for updates (current version: %s)...\n", Version)

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", *repo)
	if *targetVersion != "" {
		tag := *targetVersion
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/%s", *repo, tag)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create update request: %w", err)
	}
	req.Header.Set("User-Agent", "GoSearch-Updater/"+Version)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to contact update server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("no matching release found at %s", apiURL)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected update server response: HTTP %d", resp.StatusCode)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return fmt.Errorf("failed to parse release metadata: %w", err)
	}

	isNewer := isVersionNewer(Version, release.TagName)
	fmt.Fprintf(c.Out, "Latest release: %s (published %s)\n", release.TagName, release.PublishedAt.Format("2006-01-02"))

	if !isNewer && !*force && *targetVersion == "" {
		fmt.Fprintf(c.Out, "GoSearch is already up to date (%s).\n", Version)
		return nil
	}

	if *checkOnly {
		if isNewer {
			fmt.Fprintf(c.Out, "A newer version is available: %s -> %s\n", Version, release.TagName)
			fmt.Fprintf(c.Out, "Run 'search-engine update' to download and install.\n")
		} else {
			fmt.Fprintf(c.Out, "You are on the latest version (%s).\n", Version)
		}
		return nil
	}

	// Match expected artifact name for current OS and architecture
	expectedName := fmt.Sprintf("search-engine-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		expectedName += ".exe"
	}

	var targetAsset *ReleaseAsset
	var checksumAsset *ReleaseAsset
	for _, asset := range release.Assets {
		if asset.Name == expectedName {
			a := asset
			targetAsset = &a
		}
		if asset.Name == "checksums.txt" || asset.Name == "sha256sums.txt" {
			a := asset
			checksumAsset = &a
		}
	}

	if targetAsset == nil {
		return fmt.Errorf("release %s has no binary asset matching %s", release.TagName, expectedName)
	}

	fmt.Fprintf(c.Out, "Downloading %s (%.2f MB)...\n", targetAsset.Name, float64(targetAsset.Size)/(1024*1024))
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to locate running executable: %w", err)
	}
	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return fmt.Errorf("failed to resolve executable symlinks: %w", err)
	}

	// Download to temporary file in the same directory as the executable to guarantee same-drive atomic rename
	execDir := filepath.Dir(execPath)
	tempFile, err := os.CreateTemp(execDir, "search-engine-update-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temporary file for update: %w", err)
	}
	defer func() {
		tempFile.Close()
		_ = os.Remove(tempFile.Name())
	}()

	dlReq, err := http.NewRequest("GET", targetAsset.BrowserDownloadURL, nil)
	if err != nil {
		return err
	}
	dlReq.Header.Set("User-Agent", "GoSearch-Updater/"+Version)

	dlResp, err := client.Do(dlReq)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer dlResp.Body.Close()

	if dlResp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to download binary: HTTP %d", dlResp.StatusCode)
	}

	hasher := sha256.New()
	multiWriter := io.MultiWriter(tempFile, hasher)
	if _, err := io.Copy(multiWriter, dlResp.Body); err != nil {
		return fmt.Errorf("failed writing downloaded binary: %w", err)
	}
	_ = tempFile.Sync()
	_ = tempFile.Close()

	// Optionally verify against checksums.txt if present
	if checksumAsset != nil {
		computedSum := hex.EncodeToString(hasher.Sum(nil))
		if err := verifyChecksum(client, checksumAsset.BrowserDownloadURL, targetAsset.Name, computedSum); err != nil {
			return fmt.Errorf("checksum verification failed: %w", err)
		}
		fmt.Fprintf(c.Out, "Verified SHA-256: %s\n", computedSum)
	}

	// Ensure downloaded binary has executable permissions on unix-like systems
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tempFile.Name(), 0755); err != nil {
			return fmt.Errorf("failed to set executable permission: %w", err)
		}
	}

	// Atomically replace executable:
	// On Windows, running binaries are file-locked against writes, but CAN be renamed.
	// Step 1: rename current binary to <binary>.old
	// Step 2: rename temp downloaded binary to <binary>
	oldPath := execPath + ".old"
	_ = os.Remove(oldPath) // Remove any previous leftover .old

	if err := os.Rename(execPath, oldPath); err != nil {
		return fmt.Errorf("failed to move existing executable to %s: %w", oldPath, err)
	}

	if err := os.Rename(tempFile.Name(), execPath); err != nil {
		// Rollback rename if moving new binary fails
		_ = os.Rename(oldPath, execPath)
		return fmt.Errorf("failed to swap new binary into place: %w", err)
	}

	_ = os.Remove(oldPath) // Attempt immediate cleanup (on Windows may defer until restart)

	fmt.Fprintf(c.Out, "Successfully updated GoSearch to %s!\n", release.TagName)

	// Check if running as an active background service, and trigger restart if so
	s, err := service.New(&serviceProgram{}, &service.Config{Name: defaultServiceName})
	if err == nil {
		status, err := s.Status()
		if err == nil && status == service.StatusRunning {
			fmt.Fprintf(c.Out, "Restarting background service %q to activate new version...\n", defaultServiceName)
			if err := s.Restart(); err != nil {
				fmt.Fprintf(c.Err, "Warning: failed to restart service automatically: %v\n", err)
			} else {
				fmt.Fprintf(c.Out, "Service restarted successfully.\n")
			}
		}
	}

	return nil
}

func verifyChecksum(client *http.Client, url, filename, expectedHash string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	lines := strings.Split(string(body), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			hash := parts[0]
			name := filepath.Base(parts[1])
			if name == filename {
				if !strings.EqualFold(hash, expectedHash) {
					return fmt.Errorf("hash mismatch: expected %s, got %s", hash, expectedHash)
				}
				return nil
			}
		}
	}
	return errors.New("file not found in checksum manifest")
}

// Simple semver tag comparison (e.g. v1.2.0 vs v1.3.0)
func isVersionNewer(current, latest string) bool {
	c := strings.TrimPrefix(current, "v")
	l := strings.TrimPrefix(latest, "v")
	return l > c
}
