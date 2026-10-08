package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// TwowayCompiler compiles a voice scenario into a twoway test template and lints it.
type TwowayCompiler interface {
	// Compile returns the template and its lint report. Lint errors do not make
	// the call fail; the caller reads the report.
	Compile(ctx context.Context, scenario common.VoiceScenario, meta common.WavMeta, registry []common.ArtifactSource) (common.TwowayTemplate, common.LintReport, error)
}
