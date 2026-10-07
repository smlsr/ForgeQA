package driver

import (
	"strconv"
	"strings"
	"time"
)

// Environment variables the driver reads.
const (
	EnvTwowayBin     = "QA_TWOWAY_BIN"
	EnvTwowayBucket  = "QA_TWOWAY_BUCKET"
	EnvAllowCostly   = "QA_ALLOW_COSTLY_SKILLS"
	defaultBin       = "./twoway"
	defaultBucket    = "disk"
	defaultBind      = "127.0.0.1"
	defaultTimeout   = 480 * time.Second
	defaultPortLow   = 5100
	defaultPortHigh  = 5199
	defaultEnv       = "ci"
	defaultRunFolder = "qa-voice"
)

// DefaultDestTemplate builds the SIP destination from a route user.
const DefaultDestTemplate = "sip:{route}@127.0.0.1:5060"

// Config is the driver setting. The zero value of every field takes the
// default noted on it.
type Config struct {
	// Bin is the twoway executable, relative to Cwd or absolute. Default ./twoway.
	Bin string
	// Bucket is a GCS bucket name or exactly "disk". Default disk.
	Bucket string
	// AllowCostly lets a route of cost class high run without an approval.
	AllowCostly bool
	// Cwd is the working directory of the call, relative to the workspace root
	// (AutomatedSIP/twoway for the ADDI checkout). Default the workspace root.
	Cwd string
	// ListenBind is the address twoway listens on. Default 127.0.0.1.
	ListenBind string
	// PortRange is the inclusive range -listen ports are taken from. Default 5100-5199.
	PortRange [2]int
	// Timeout bounds one call. Default 480 s.
	Timeout time.Duration
	// DestTemplate turns a route user into the SIP destination; {route} is replaced.
	// Default DefaultDestTemplate.
	DestTemplate string
	// DiskBucketDir is where a `disk` bucket keeps its objects, relative to the
	// workspace root. Default the output folder of the call, which is where the
	// voice-mock writes them; the ADDI twoway uses data/buckets.
	DiskBucketDir string
	// Env is the environment routes must be enabled in: ci, local or staging. Default ci.
	Env string
	// ProjectID is recorded on approval requests.
	ProjectID string
}

// ConfigFromEnv reads QA_TWOWAY_BIN, QA_TWOWAY_BUCKET and QA_ALLOW_COSTLY_SKILLS
// through getenv. Unset keys keep their defaults.
func ConfigFromEnv(getenv func(string) string) Config {
	allow, _ := strconv.ParseBool(strings.TrimSpace(getenv(EnvAllowCostly)))
	return Config{
		Bin:         strings.TrimSpace(getenv(EnvTwowayBin)),
		Bucket:      strings.TrimSpace(getenv(EnvTwowayBucket)),
		AllowCostly: allow,
	}
}

func (c Config) withDefaults() Config {
	if c.Bin == "" {
		c.Bin = defaultBin
	}
	if c.Bucket == "" {
		c.Bucket = defaultBucket
	}
	if c.ListenBind == "" {
		c.ListenBind = defaultBind
	}
	if c.PortRange == [2]int{} {
		c.PortRange = [2]int{defaultPortLow, defaultPortHigh}
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}
	if c.DestTemplate == "" {
		c.DestTemplate = DefaultDestTemplate
	}
	if c.Env == "" {
		c.Env = defaultEnv
	}
	return c
}
