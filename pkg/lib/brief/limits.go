package brief

import (
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Defaults of the brief.* config keys and of the tool-call cap.
const (
	DefaultMaxTokens    = 60000
	DefaultMaxMinutes   = 10
	DefaultMaxToolCalls = 40
)

// Limits bound one research loop.
type Limits struct {
	// MaxTokens stops the loop once the model calls have spent this many tokens;
	// one final call then asks for the partial brief.
	MaxTokens int
	// MaxMinutes is the wall-clock budget of the loop.
	MaxMinutes int
	// MaxToolCalls caps the tool calls of the loop.
	MaxToolCalls int
	// MaxWall, when set, replaces MaxMinutes with a finer bound.
	MaxWall time.Duration
}

// LimitsFrom reads brief.maxTokens and brief.maxMinutes; a missing or zero
// value takes the default. The tool-call cap has no config key.
func LimitsFrom(cfg *common.BriefConfig) Limits {
	l := Limits{MaxTokens: DefaultMaxTokens, MaxMinutes: DefaultMaxMinutes, MaxToolCalls: DefaultMaxToolCalls}
	if cfg == nil {
		return l
	}
	if cfg.MaxTokens > 0 {
		l.MaxTokens = cfg.MaxTokens
	}
	if cfg.MaxMinutes > 0 {
		l.MaxMinutes = cfg.MaxMinutes
	}
	return l
}

func (l Limits) withDefaults() Limits {
	if l.MaxTokens <= 0 {
		l.MaxTokens = DefaultMaxTokens
	}
	if l.MaxMinutes <= 0 {
		l.MaxMinutes = DefaultMaxMinutes
	}
	if l.MaxToolCalls <= 0 {
		l.MaxToolCalls = DefaultMaxToolCalls
	}
	return l
}

// Wall is the wall-clock budget as a duration.
func (l Limits) Wall() time.Duration {
	if l.MaxWall > 0 {
		return l.MaxWall
	}
	return time.Duration(l.MaxMinutes) * time.Minute
}
