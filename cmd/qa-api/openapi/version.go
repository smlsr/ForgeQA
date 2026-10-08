package openapi

import (
	"encoding/json"
	"net/http"
	"runtime/debug"

	"github.com/go-chi/chi/v5"
)

// VersionPath is the route of the version endpoint; it is listed in
// pkg/lib/auth/routes.go.
const VersionPath = "/v1/version"

// SchemaVersion is the number of the newest file in db/migrations. A test
// compares it with the directory, so a new migration without this bump fails.
const SchemaVersion = "009"

// Commit and BuildTime may be stamped at link time:
//
//	-X bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/openapi.Commit=<sha>
//
// Without them the VCS data Go records in the binary is used.
var (
	Commit    = ""
	BuildTime = ""
)

// VersionInfo is the body of GET /v1/version.
type VersionInfo struct {
	Version       string `json:"version"`
	Commit        string `json:"commit"`
	BuildTime     string `json:"buildTime"`
	SchemaVersion string `json:"schemaVersion"`
}

// NewVersionInfo reports version (the VERSION file, stamped into main.version)
// with the commit, build time and schema version of this binary.
func NewVersionInfo(version string) VersionInfo {
	info := VersionInfo{Version: version, Commit: Commit, BuildTime: BuildTime, SchemaVersion: SchemaVersion}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch {
			case s.Key == "vcs.revision" && info.Commit == "":
				info.Commit = s.Value
			case s.Key == "vcs.time" && info.BuildTime == "":
				info.BuildTime = s.Value
			}
		}
	}
	if info.Commit == "" {
		info.Commit = "unknown"
	}
	if info.BuildTime == "" {
		info.BuildTime = "unknown"
	}
	return info
}

// MountVersion registers GET /v1/version on r, which must sit inside the auth
// middleware group.
func MountVersion(r chi.Router, info VersionInfo) {
	body, err := json.Marshal(info)
	if err != nil {
		return
	}
	r.Get(VersionPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}
