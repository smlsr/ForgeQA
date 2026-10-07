package driver

import (
	"strconv"
	"strings"
	"time"
)

// Configuration keys (docs/technical/contracts/CONFIG-KEYS.md).
const (
	EnvBin         = "QA_TWOWAY_BIN"
	EnvBucket      = "QA_TWOWAY_BUCKET"
	EnvAllowCostly = "QA_ALLOW_COSTLY_SKILLS"
)

// BucketDisk is the -bucket value that makes twoway read artifacts from a
// local directory instead of a GCS bucket.
const BucketDisk = "disk"

// Defaults of a Config.
const (
	DefaultBin        = "./twoway"
	DefaultWorkDir    = ".qa-voice"
	DefaultSIPHost    = "127.0.0.1:5060"
	DefaultListenBind = "127.0.0.1"
	DefaultPortMin    = 5100
	DefaultPortMax    = 5199
	DefaultTimeout    = 480 * time.Second
	defaultPollEvery  = 500 * time.Millisecond
)

// Config is what the driver needs from the environment. The zero value is
// usable: the defaults above, bucket disk, ci, costly routes refused.
type Config struct {
	// Bin is the twoway binary (QA_TWOWAY_BIN). A relative path such as ./twoway
	// is resolved against Cwd. Default ./twoway.
	Bin string
	// Cwd is the working directory of the call inside the workspace; the real
	// twoway reads templates relative to AutomatedSIP/twoway. Default: the workspace root.
	Cwd string
	// Bucket is the artifact bucket (QA_TWOWAY_BUCKET): a GCS name or exactly "disk". Default disk.
	Bucket string
	// DiskDir is the workspace directory twoway writes artifacts to in disk
	// mode. Default: the directory of the run.
	DiskDir string
	// AllowCostly lets a route of cost class high run without an approval
	// (QA_ALLOW_COSTLY_SKILLS=true).
	AllowCostly bool
	// Env is the environment routes are matched against: ci, local or staging. Default ci.
	Env string
	// WorkDir holds one directory per run inside the workspace. Default .qa-voice.
	WorkDir string
	// SIPHost completes a route that is a bare user into a SIP URI. Default 127.0.0.1:5060.
	SIPHost string
	// ListenBind and the port range are where twoway listens for the callback.
	ListenBind string
	PortMin    int
	PortMax    int
	// Timeout bounds one twoway call. It has to cover twoway's own 480 s wait
	// for the STATS object. Default 480 s.
	Timeout time.Duration
	// ArtifactWait is how long a missing bucket object is polled for after the
	// call. Default 0: twoway has loaded every object itself before it exits.
	ArtifactWait time.Duration
	// PollEvery is the interval of that polling. Default 500 ms.
	PollEvery time.Duration
}

// ConfigFromEnv reads QA_TWOWAY_BIN, QA_TWOWAY_BUCKET and QA_ALLOW_COSTLY_SKILLS
// through getenv; every other field keeps its default.
func ConfigFromEnv(getenv func(string) string) Config {
	c := Config{Bin: getenv(EnvBin), Bucket: getenv(EnvBucket)}
	if v, err := strconv.ParseBool(strings.TrimSpace(getenv(EnvAllowCostly))); err == nil {
		c.AllowCostly = v
	}
	return c.withDefaults()
}

func (c Config) withDefaults() Config {
	if c.Bin == "" {
		c.Bin = DefaultBin
	}
	if c.Bucket == "" {
		c.Bucket = BucketDisk
	}
	if c.Env == "" {
		c.Env = EnvCI
	}
	if c.WorkDir == "" {
		c.WorkDir = DefaultWorkDir
	}
	if c.SIPHost == "" {
		c.SIPHost = DefaultSIPHost
	}
	if c.ListenBind == "" {
		c.ListenBind = DefaultListenBind
	}
	if c.PortMin == 0 && c.PortMax == 0 {
		c.PortMin, c.PortMax = DefaultPortMin, DefaultPortMax
	}
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	if c.PollEvery <= 0 {
		c.PollEvery = defaultPollEvery
	}
	return c
}
