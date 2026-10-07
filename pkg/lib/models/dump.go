package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// dump writes one prompt and its completion to QA_MODEL_DEBUG_DUMP. It is the
// only place bodies leave memory, it works only when QA_ENV is dev, and the
// file stays on the local disk (mode 0600). A failure is logged without the body.
func (r *Router) dump(ctx context.Context, info callInfo, chat ChatRequest, answer string) {
	if r.cfg.DebugDumpDir == "" || r.cfg.Env != "dev" {
		return
	}
	body, err := json.MarshalIndent(map[string]any{
		"at":       time.Now().UTC().Format(time.RFC3339Nano),
		"logical":  info.logical,
		"provider": info.route.Provider,
		"model":    info.route.Model,
		"system":   chat.System,
		"messages": chat.Messages,
		"schema":   chat.JSONSchema,
		"answer":   answer,
	}, "", "  ")
	if err == nil {
		err = os.MkdirAll(r.cfg.DebugDumpDir, 0o700)
	}
	if err == nil {
		name := strconv.FormatInt(time.Now().UnixMilli(), 10) + "-" + info.logical + "-" + ids.New() + ".json"
		err = os.WriteFile(filepath.Join(r.cfg.DebugDumpDir, name), body, 0o600)
	}
	if err != nil {
		logger := log.FromCtx(ctx)
		logger.Warn().Err(err).Msg("model_debug_dump_failed")
	}
}
