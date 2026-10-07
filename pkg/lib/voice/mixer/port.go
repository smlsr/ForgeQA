package mixer

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port implements ports.Mixer on top of Build. The clip at index i of the slice
// is the audio of turn i.
type Port struct {
	// RouteLeadInMs is the route's greetingLeadInMs; 0 leaves the default.
	RouteLeadInMs int
}

var _ ports.Mixer = Port{}

// Build implements ports.Mixer.
func (p Port) Build(ctx context.Context, scenario common.VoiceScenario, clips []common.AudioClip) (common.AudioClip, error) {
	if len(clips) == 0 {
		return common.AudioClip{}, invalid("no clips to mix")
	}
	byTurn := make(map[int]Clip, len(clips))
	for i, c := range clips {
		byTurn[i] = c
	}
	w, _, err := Build(ctx, scenario, byTurn, WithRouteLeadIn(p.RouteLeadInMs))
	if err != nil {
		return common.AudioClip{}, err
	}
	return common.AudioClip{
		Format: WAVFormat, SampleRate: SampleRate, Channels: 2, DurationMs: int64(w.DurationMs), Data: w.Bytes,
	}, nil
}
