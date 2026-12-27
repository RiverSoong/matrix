// Package update checks GitHub Releases for newer Matrix builds, downloads the
// archive for the running platform and installs it. Nothing here sends
// telemetry or starts background work on import: the UI decides when to check
// and when to install.
//
// Every downloaded archive is verified against checksums.txt published in the
// same release before it is unpacked or installed.
package update

import (
	"errors"
	"net/http"
	"runtime"
	"time"

	"github.com/riversoong/matrix/internal/version"
	vivauiupdate "github.com/vivaui/viva/update"
)

const (
	// APIURL is the GitHub Releases endpoint for the latest stable release.
	APIURL = "https://api.github.com/repos/riversoong/matrix/releases/latest"
	// Repo is the GitHub repository that publishes installers.
	Repo = "riversoong/matrix"
	// AppBundleID is the macOS bundle identifier checked before installing.
	AppBundleID = "io.github.riversoong.rskit.matrix"

	requestTimeout  = 20 * time.Second
	maxMetaBytes    = 1 << 20   // 1 MiB for release metadata and checksums
	maxAssetBytes   = 256 << 20 // 256 MiB for one installer archive
	maxExtractSize  = 512 << 20 // 512 MiB total unpacked bytes
	maxExtractFiles = 4096
)

var (
	// ErrUpToDate reports that the latest published version is not newer than
	// the running one. Callers normally treat this as a non-error.
	ErrUpToDate = errors.New("update: already running the latest version")
	// ErrNoAsset reports that the release has no verified archive for this
	// platform and architecture.
	ErrNoAsset = errors.New("update: no verified installer for this platform")
	// ErrChecksum reports a missing or mismatched SHA-256 digest.
	ErrChecksum = errors.New("update: archive checksum mismatch")
	// ErrNotWritable reports that the running installation cannot be replaced.
	ErrNotWritable = errors.New("update: application cannot be replaced")
	// ErrManagedExternally reports an installation owned by a package manager.
	ErrManagedExternally = errors.New("update: application is managed by a package manager")
	// ErrUnsafeArchive reports paths or entries that could escape the staging dir.
	ErrUnsafeArchive = errors.New("update: archive is not safe to unpack")
)

// Config controls how updates are discovered. Zero values use the production
// GitHub endpoint, the running version and the current platform. Tests inject
// an httptest TLS server through APIURL, HTTPClient and AllowedHosts.
type Config struct {
	APIURL       string
	HTTPClient   *http.Client
	AllowedHosts []string
	Version      string
	OS           string
	Arch         string
}

// Asset describes one verified downloadable installer.
type Asset struct {
	Name   string
	URL    string
	Size   int64
	SHA256 string
	Format string // "dmg", "zip" or "tar.gz"
}

// Release is the newest stable version with its installer for this platform.
type Release struct {
	Version string // without the leading "v"
	Tag     string
	Notes   string
	Asset   Asset
	// Hosts is the download host allowlist discovered alongside this release.
	Hosts []string
	// httpClient carries the client used to discover this release to Download.
	httpClient *http.Client
}

// Compare orders two semantic versions, ignoring a leading "v" and build
// metadata. It returns -1, 0 or 1, or an error for unparseable versions.
func Compare(a, b string) (int, error) { return vivauiupdate.Compare(a, b) }

// CurrentVersion returns the version compiled into this binary.
func CurrentVersion() string { return version.Version }

func (c Config) normalized() Config {
	if c.APIURL == "" {
		c.APIURL = APIURL
	}
	if c.AllowedHosts == nil {
		c.AllowedHosts = []string{
			"api.github.com", "github.com",
			"objects.githubusercontent.com", "release-assets.githubusercontent.com",
		}
	}
	if c.Version == "" {
		c.Version = version.Version
	}
	if c.OS == "" {
		c.OS = runtime.GOOS
	}
	if c.Arch == "" {
		c.Arch = runtime.GOARCH
	}
	return c
}
