package mixer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

const audible = -40.0

// esEnScenario is a four-turn ES/EN call with clips from the mock TTS.
func esEnScenario(t *testing.T, audio *common.VoiceAudio) (common.VoiceScenario, map[int]Clip) {
	t.Helper()
	turns := []common.VoiceTurn{
		caller(common.VoiceTurn{Lang: "es-US", Text: "Hola, quisiera pagar mi factura"}),
		agent(common.VoiceTurn{Lang: "en-US", Text: "Sure, may I have your account number"}),
		caller(common.VoiceTurn{Lang: "es-US", Text: "Es el cuatro cinco seis"}),
		agent(common.VoiceTurn{Lang: "en-US", Text: "Thank you, one moment please"}),
	}
	synth := fakes.NewSynthesizer()
	clips := map[int]Clip{}
	for i, turn := range turns {
		c, err := synth.Synthesize(context.Background(), common.SynthRequest{Text: turn.Text, Language: turn.Lang})
		if err != nil {
			t.Fatalf("Synthesize turn %d: %v", i, err)
		}
		clips[i] = c
	}
	return scenario(audio, turns...), clips
}

func TestMixer_AC1_fourTurnESENStereoLayout(t *testing.T) {
	sc, clips := esEnScenario(t, &common.VoiceAudio{HangupOffsetMs: 90})
	w, tl, a := mustBuild(t, sc, clips)

	info, err := parseWAV(w.Bytes)
	if err != nil {
		t.Fatalf("parseWAV: %v", err)
	}
	if info.channels != 2 || info.rate != 8000 || binary.LittleEndian.Uint16(w.Bytes[34:]) != 16 {
		t.Fatalf("WAV is %d channels at %d Hz, %d bit; want 2 channels, 8000 Hz, 16 bit", info.channels, info.rate, binary.LittleEndian.Uint16(w.Bytes[34:]))
	}
	if len(tl) != 4 {
		t.Fatalf("timeline has %d entries, want 4", len(tl))
	}
	for i, e := range tl {
		if e.StartMs%PacketMs != 0 {
			t.Errorf("turn %d starts at %d ms, not a multiple of 20 ms", i, e.StartMs)
		}
		clipMs := int(clips[i].DurationMs)
		from, to := e.StartMs, e.StartMs+clipMs
		on, off := "L", "R"
		if e.Party == "agent" {
			on, off = "R", "L"
		}
		if got := a.RMSdBFS(on, from, to); got < audible {
			t.Errorf("turn %d (%s): channel %s RMS %.1f dBFS, want energy", i, e.Party, on, got)
		}
		if got := a.RMSdBFS(off, from, to); got > SilenceFloorDBFS {
			t.Errorf("turn %d (%s): channel %s RMS %.1f dBFS, want none", i, e.Party, off, got)
		}
	}
	if want := ceilDiv(a.Samples, 160); w.Packets != want || a.Packets != want {
		t.Errorf("packets = %d (analysis %d), want ceil(%d/160) = %d", w.Packets, a.Packets, a.Samples, want)
	}
	if a.Samples%PacketSamples == 0 {
		t.Errorf("total %d samples is a whole number of packets; the 90 ms hangup should make ceil matter", a.Samples)
	}
	if want := float64(a.Samples) / 8000; w.AudioLengthSec() != want {
		t.Errorf("audio length = %v s, want %v s", w.AudioLengthSec(), want)
	}
	if w.ChannelMap["caller"] != "L" || w.ChannelMap["agent"] != "R" {
		t.Errorf("channel map = %v, want caller L and agent R", w.ChannelMap)
	}
}

func TestMixer_AC2_dtmfDetectedInOrderOnCallerChannelOnly(t *testing.T) {
	sc := scenario(nil,
		caller(common.VoiceTurn{Text: "my pin is", DTMF: "12#"}),
		agent(common.VoiceTurn{Text: "thank you"}),
	)
	clips := map[int]Clip{0: rawTone(440, 1200, 8000), 1: rawTone(300, 900, 8000)}
	_, tl, a := mustBuild(t, sc, clips)

	win := tl[0]
	if got := a.DigitsIn("L", win.StartMs, win.EndMs); got != "12#" {
		t.Errorf("digits on the caller channel inside the turn window = %q, want %q (events %+v)", got, "12#", a.DTMF)
	}
	if got := a.Digits("L"); got != "12#" {
		t.Errorf("digits on the caller channel overall = %q, want %q", got, "12#")
	}
	if got := a.Digits("R"); got != "" {
		t.Errorf("digits on the agent channel = %q, want none", got)
	}
	for i := 1; i < len(a.DTMF); i++ {
		if a.DTMF[i].StartMs < a.DTMF[i-1].EndMs {
			t.Errorf("events %+v and %+v overlap in time", a.DTMF[i-1], a.DTMF[i])
		}
	}
}

func TestMixer_AC3_pcmuQuantizesAndPcm16DoesNot(t *testing.T) {
	build := func(codec string) (WAV, []TimelineEntry, Analysis) {
		sc := scenario(&common.VoiceAudio{Codec: codec},
			caller(common.VoiceTurn{Text: "a", DTMF: "5"}),
			agent(common.VoiceTurn{Text: "b"}),
		)
		return mustBuild(t, sc, map[int]Clip{0: rawTone(437, 1500, 9000), 1: rawTone(611, 1500, 9000)})
	}
	wu, tlu, au := build("pcmu")
	wp, tlp, ap := build("pcm16")

	if len(tlu) != len(tlp) {
		t.Fatalf("timelines differ in length: %d vs %d", len(tlu), len(tlp))
	}
	for i := range tlu {
		if tlu[i] != tlp[i] {
			t.Errorf("turn %d timeline differs by codec: pcmu %+v, pcm16 %+v", i, tlu[i], tlp[i])
		}
	}
	if wu.Samples != wp.Samples || wu.Packets != wp.Packets {
		t.Errorf("length differs by codec: pcmu %d samples, pcm16 %d", wu.Samples, wp.Samples)
	}

	table := map[int16]bool{}
	for u := 0; u < 256; u++ {
		table[mulawDecode(byte(u))] = true
	}
	distinct := func(a Analysis) (n int, offTable int) {
		seen := map[int16]bool{}
		for ch := range a.pcm {
			for _, v := range a.pcm[ch] {
				seen[v] = true
				if !table[v] {
					offTable++
				}
			}
		}
		return len(seen), offTable
	}
	if n, off := distinct(au); off != 0 || n > 255 {
		t.Errorf("pcmu: %d distinct values, %d samples outside the mu-law decode table; want at most 255 and 0", n, off)
	}
	if n, off := distinct(ap); off == 0 || n <= 255 {
		t.Errorf("pcm16: %d distinct values, %d samples off the mu-law table; want unquantized audio", n, off)
	}
	for ch := range au.pcm {
		for i, v := range au.pcm[ch] {
			if mulawDecode(mulawEncode(v)) != v {
				t.Fatalf("pcmu channel %d sample %d = %d is not a fixed point of encode/decode", ch, i, v)
			}
		}
	}
	if a, b := au.Channels[0].RMSdBFS, ap.Channels[0].RMSdBFS; math.Abs(a-b) > 0.5 {
		t.Errorf("caller RMS differs by %.2f dB between codecs; mu-law should be transparent to loudness", a-b)
	}
}

func TestMixer_AC4_leadInAndOverlapWithoutClipping(t *testing.T) {
	sc := scenario(&common.VoiceAudio{LeadInMs: 3000, Codec: "pcmu"},
		caller(common.VoiceTurn{Text: "hello"}),
		agent(common.VoiceTurn{Text: "long answer"}),
		caller(common.VoiceTurn{Text: "interrupt", StartMs: 12000, Overlap: true}),
	)
	clips := map[int]Clip{0: rawTone(440, 2000, 9000), 1: rawTone(600, 11000, 9000), 2: rawTone(900, 2000, 9000)}
	_, tl, a := mustBuild(t, sc, clips)

	if first := a.Channels[0].FirstSoundMs; first < 3000 {
		t.Errorf("first caller sample at %d ms, want >= 3000", first)
	}
	if tl[2].StartMs != 12000 {
		t.Fatalf("overlap turn starts at %d ms, want 12000", tl[2].StartMs)
	}
	if tl[1].EndMs <= 12000 {
		t.Fatalf("agent turn ends at %d ms; the test needs it to span the overlap", tl[1].EndMs)
	}
	from, to := 12000, 14000
	if l, r := a.RMSdBFS("L", from, to), a.RMSdBFS("R", from, to); l < audible || r < audible {
		t.Errorf("overlap region RMS L %.1f dBFS, R %.1f dBFS; want energy on both", l, r)
	}
	for _, ch := range a.Channels {
		if ch.PeakdBFS >= 0 {
			t.Errorf("channel %s peaks at %.2f dBFS, want < 0", ch.Name, ch.PeakdBFS)
		}
	}
}

func TestMixer_AC5_channelMappingDefaultAndSwapped(t *testing.T) {
	turns := []common.VoiceTurn{caller(common.VoiceTurn{Text: "a"}), agent(common.VoiceTurn{Text: "b"})}
	clips := map[int]Clip{0: rawTone(440, 1000, 8000), 1: rawTone(600, 1000, 8000)}
	for _, tc := range []struct {
		name         string
		audio        *common.VoiceAudio
		callerCh     string
		wantCallerCh string
	}{
		{"default", nil, "L", "L"},
		{"empty channels", &common.VoiceAudio{}, "L", "L"},
		{"swapped", &common.VoiceAudio{Channels: common.VoiceChannels{Caller: "R", Agent: "L"}}, "R", "R"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, tl, a := mustBuild(t, scenario(tc.audio, turns...), clips)
			other := map[string]string{"L": "R", "R": "L"}[tc.callerCh]
			if w.ChannelMap["caller"] != tc.wantCallerCh || w.ChannelMap["agent"] != other {
				t.Errorf("channel map = %v", w.ChannelMap)
			}
			c, ag := tl[0], tl[1]
			if a.RMSdBFS(tc.callerCh, c.StartMs, c.EndMs) < audible || a.RMSdBFS(other, c.StartMs, c.EndMs) > SilenceFloorDBFS {
				t.Errorf("caller turn is not only on %s", tc.callerCh)
			}
			if a.RMSdBFS(other, ag.StartMs, ag.EndMs) < audible || a.RMSdBFS(tc.callerCh, ag.StartMs, ag.EndMs) > SilenceFloorDBFS {
				t.Errorf("agent turn is not only on %s", other)
			}
		})
	}
}

func TestMixer_AC5_turnStartsAlignToPackets(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 3007},
		caller(common.VoiceTurn{Text: "a"}),
		agent(common.VoiceTurn{Text: "b", GapMs: 713}),
		caller(common.VoiceTurn{Text: "c", StartMs: 12013}),
		agent(common.VoiceTurn{Text: "d"}),
	)
	clips := map[int]Clip{}
	for i := range sc.Turns {
		clips[i] = rawTone(440, 1011, 8000)
	}
	_, tl, a := mustBuild(t, sc, clips)
	for i, e := range tl {
		if e.StartMs%PacketMs != 0 {
			t.Errorf("turn %d starts at %d ms", i, e.StartMs)
		}
	}
	if tl[0].StartMs != 3020 {
		t.Errorf("first turn at %d ms, want the 3007 ms lead-in rounded up to 3020", tl[0].StartMs)
	}
	if tl[2].StartMs != 12020 {
		t.Errorf("explicit startMs 12013 gave %d ms, want 12020", tl[2].StartMs)
	}
	if got := a.Channels[0].FirstSoundMs; got < 3020 {
		t.Errorf("first sound at %d ms, want >= 3020", got)
	}
	// 3020 + 1011 ms clip = 4031 ms; +713 ms gap = 4744 ms; rounds up to 4760 ms.
	if tl[1].StartMs != 4760 {
		t.Errorf("gap turn at %d ms, want 4760", tl[1].StartMs)
	}
	// the unaligned clip end (4031 ms) is reported rounded up to a whole millisecond.
	if tl[0].EndMs != 4031 {
		t.Errorf("first turn ends at %d ms, want 4031", tl[0].EndMs)
	}
}

func TestMixer_AC5_defaultGapAndSequentialTurns(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 1000},
		caller(common.VoiceTurn{Text: "a"}), agent(common.VoiceTurn{Text: "b"}), caller(common.VoiceTurn{Text: "c", GapMs: 200}),
	)
	clips := map[int]Clip{0: rawTone(440, 1000, 8000), 1: rawTone(440, 1000, 8000), 2: rawTone(440, 1000, 8000)}
	_, tl, _ := mustBuild(t, sc, clips)
	want := []int{1000, 2600, 3800}
	for i, e := range tl {
		if e.StartMs != want[i] {
			t.Errorf("turn %d starts at %d ms, want %d (600 ms default gap, 200 ms explicit)", i, e.StartMs, want[i])
		}
	}
}

func TestMixer_AC5_overlapWithoutStartMsStartsMidPrevious(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 1000},
		agent(common.VoiceTurn{Text: "a"}), caller(common.VoiceTurn{Text: "b", Overlap: true}),
	)
	_, tl, a := mustBuild(t, sc, map[int]Clip{0: rawTone(440, 2000, 8000), 1: rawTone(700, 2000, 8000)})
	if tl[1].StartMs != 2000 {
		t.Fatalf("overlap turn starts at %d ms, want the midpoint 2000 ms", tl[1].StartMs)
	}
	if l, r := a.RMSdBFS("L", 2000, 3000), a.RMSdBFS("R", 2000, 3000); l < audible || r < audible {
		t.Errorf("overlap window L %.1f R %.1f dBFS, want energy on both", l, r)
	}
}

func TestMixer_AC5_overlapWithoutFlagIsInvalid(t *testing.T) {
	sc := scenario(nil,
		caller(common.VoiceTurn{Text: "a"}), agent(common.VoiceTurn{Text: "b", StartMs: 4000}),
	)
	_, _, err := Build(context.Background(), sc, map[int]Clip{0: rawTone(440, 2000, 8000), 1: rawTone(440, 500, 8000)})
	if !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "overlap") {
		t.Errorf("err = %v, want ErrInvalid that names overlap", err)
	}
}

func TestMixer_AC5_additiveOverlapIsGuardedAgainstClipping(t *testing.T) {
	x := []float64{0, 20000, 30000 + 25000, -40000, 100}
	limit(x)
	var peak float64
	for _, v := range x {
		peak = math.Max(peak, math.Abs(v))
	}
	if peak > ceiling+1e-9 {
		t.Errorf("peak after limit = %v, want <= %v", peak, ceiling)
	}
	quiet := []float64{1, -2, 3}
	limit(quiet)
	if quiet[0] != 1 || quiet[1] != -2 || quiet[2] != 3 {
		t.Errorf("limit changed a signal under the ceiling: %v", quiet)
	}

	// A single spike forces a huge normalization gain; the guard must keep it under 0 dBFS.
	spike := make([]byte, 2*8000)
	binary.LittleEndian.PutUint16(spike[2*4000:], 20000)
	sc := scenario(&common.VoiceAudio{Codec: "pcm16"}, caller(common.VoiceTurn{Text: "spike"}))
	_, _, a := mustBuild(t, sc, map[int]Clip{0: {Format: WAVFormat, SampleRate: 8000, Channels: 1, Data: spike}})
	if a.Channels[0].PeakdBFS >= 0 {
		t.Errorf("spike peaks at %.2f dBFS, want < 0", a.Channels[0].PeakdBFS)
	}
}

func TestMixer_AC5_leadInResolution(t *testing.T) {
	clips := map[int]Clip{0: rawTone(440, 500, 8000)}
	first := func(audio *common.VoiceAudio, opts ...Option) int {
		_, tl, _ := mustBuild(t, scenario(audio, caller(common.VoiceTurn{Text: "a"})), clips, opts...)
		return tl[0].StartMs
	}
	if got := first(nil); got != 3000 {
		t.Errorf("default lead-in = %d ms, want 3000", got)
	}
	if got := first(nil, WithRouteLeadIn(4500)); got != 4500 {
		t.Errorf("route lead-in = %d ms, want 4500", got)
	}
	if got := first(&common.VoiceAudio{LeadInMs: 1200}, WithRouteLeadIn(4500)); got != 1200 {
		t.Errorf("scenario lead-in = %d ms, want 1200 (it beats the route)", got)
	}
	sc := scenario(nil, caller(common.VoiceTurn{Text: "a", StartMs: 100}))
	_, tl, _ := mustBuild(t, sc, clips)
	if tl[0].StartMs != 3000 {
		t.Errorf("startMs 100 gave %d ms, want it raised to the 3000 ms lead-in", tl[0].StartMs)
	}
}

func TestMixer_AC5_hangupOffsetAddsTrailingSilence(t *testing.T) {
	sc := func(h int) common.VoiceScenario {
		return scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 1000, HangupOffsetMs: h}, caller(common.VoiceTurn{Text: "a"}))
	}
	clips := map[int]Clip{0: rawTone(440, 1000, 8000)}
	w0, _, _ := mustBuild(t, sc(0), clips)
	w1, tl, a := mustBuild(t, sc(1500), clips)
	if w1.DurationMs-w0.DurationMs != 1500 {
		t.Errorf("hangup 1500 ms added %d ms", w1.DurationMs-w0.DurationMs)
	}
	if tl[0].EndMs != 2000 {
		t.Errorf("turn end = %d ms; the hangup offset must not move it", tl[0].EndMs)
	}
	if a.RMSdBFS("L", 2000, w1.DurationMs) > SilenceFloorDBFS {
		t.Error("trailing silence has energy")
	}
	last := a.Channels[0].Silence[len(a.Channels[0].Silence)-1]
	if last.StartMs > 2020 || last.EndMs != w1.DurationMs {
		t.Errorf("last silence span %+v, want it to start near 2000 ms and end at %d ms", last, w1.DurationMs)
	}
}

func TestMixer_AC5_normalizationToMinus20dBFSPerChannel(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16"},
		caller(common.VoiceTurn{Text: "quiet"}), agent(common.VoiceTurn{Text: "loud"}),
	)
	clips := map[int]Clip{0: rawTone(440, 2000, 500), 1: rawTone(600, 2000, 30000)}
	_, tl, a := mustBuild(t, sc, clips)
	for i, ch := range []string{"L", "R"} {
		got := a.RMSdBFS(ch, tl[i].StartMs, tl[i].EndMs)
		if math.Abs(got-TargetRMSdBFS) > 0.3 {
			t.Errorf("channel %s speech RMS = %.2f dBFS, want %.1f", ch, got, TargetRMSdBFS)
		}
	}

	both := scenario(&common.VoiceAudio{Codec: "pcmu"}, caller(common.VoiceTurn{Text: "x"}), caller(common.VoiceTurn{Text: "y"}))
	_, tl2, a2 := mustBuild(t, both, map[int]Clip{0: rawTone(440, 1000, 2000), 1: rawTone(440, 1000, 6000)})
	r0, r1 := a2.RMSdBFS("L", tl2[0].StartMs, tl2[0].EndMs), a2.RMSdBFS("L", tl2[1].StartMs, tl2[1].EndMs)
	if math.Abs(r0-r1) < 8 {
		t.Errorf("one gain per channel keeps relative turn levels: %.1f vs %.1f dBFS differ by %.1f dB, want about 9.5", r0, r1, math.Abs(r0-r1))
	}
	if r := a2.Channels[0].RMSdBFS; r > TargetRMSdBFS+0.5 {
		t.Errorf("whole-channel RMS %.1f dBFS is above the target %.1f", r, TargetRMSdBFS)
	}
}

func TestMixer_AC5_dtmfLevelAndTiming(t *testing.T) {
	x, err := dtmfSamples("1")
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 1600 {
		t.Fatalf("one digit is %d samples, want 100 ms on + 100 ms off = 1600", len(x))
	}
	var peak float64
	for i, v := range x {
		peak = math.Max(peak, math.Abs(v))
		if i >= 800 && v != 0 {
			t.Fatalf("sample %d in the off period is %v", i, v)
		}
	}
	if db := 20 * math.Log10(peak/fullScale); math.Abs(db-(-6)) > 0.2 {
		t.Errorf("DTMF peak = %.2f dBFS, want -6", db)
	}
	if _, err := dtmfSamples("1x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("digit x: err = %v, want ErrInvalid", err)
	}
}

func TestMixer_AC5_dtmfEveryDigitRoundTrips(t *testing.T) {
	const digits = "0123456789ABCD*#"
	x, err := dtmfSamples(digits)
	if err != nil {
		t.Fatal(err)
	}
	ev := detectDTMF("L", toInt16(x))
	var got strings.Builder
	for i, e := range ev {
		got.WriteString(e.Digit)
		if want := i * 200; e.StartMs < want-10 || e.EndMs > want+110 {
			t.Errorf("digit %s at [%d,%d] ms, want inside [%d,%d]", e.Digit, e.StartMs, e.EndMs, want-10, want+110)
		}
	}
	if got.String() != digits {
		t.Errorf("detected %q, want %q", got.String(), digits)
	}
	rep, _ := dtmfSamples("11")
	if ev := detectDTMF("L", toInt16(rep)); len(ev) != 2 {
		t.Errorf("11 gave %d events, want 2 (the off period separates them)", len(ev))
	}
}

func TestMixer_AC5_dtmfIgnoresSpeechLikeAndSilentAudio(t *testing.T) {
	tone := func(freqs ...float64) []int16 {
		x := make([]float64, 4000)
		for i := range x {
			for _, f := range freqs {
				x[i] += 4000 * math.Sin(2*math.Pi*f*float64(i)/SampleRate)
			}
		}
		return toInt16(x)
	}
	cases := map[string][]int16{
		"silence":            make([]int16, 4000),
		"single 440 Hz":      tone(440),
		"single row tone":    tone(697),
		"two row tones":      tone(697, 941),
		"row plus off tone":  tone(697, 1100),
		"three keypad tones": tone(697, 1209, 1336),
		"harmonics":          tone(220, 440, 880, 1760),
	}
	for name, x := range cases {
		if ev := detectDTMF("L", x); len(ev) != 0 {
			t.Errorf("%s: detected %+v, want nothing", name, ev)
		}
	}
	blip := make([]float64, 400)
	one, _ := dtmfSamples("1")
	copy(blip, one[:320])
	if ev := detectDTMF("L", toInt16(blip)); len(ev) != 0 {
		t.Errorf("a 40 ms blip is %+v, want nothing", ev)
	}
}

func TestMixer_AC5_dtmfOnlyTurnAndAgentDigits(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcmu"},
		caller(common.VoiceTurn{DTMF: "5"}),
		agent(common.VoiceTurn{Text: "ok", DTMF: "9*"}),
	)
	_, tl, a := mustBuild(t, sc, map[int]Clip{1: rawTone(500, 800, 8000)})
	if got := a.DigitsIn("L", tl[0].StartMs, tl[0].EndMs); got != "5" {
		t.Errorf("dtmf-only caller turn: digits %q, want 5", got)
	}
	if got := a.DigitsIn("R", tl[1].StartMs, tl[1].EndMs); got != "9*" {
		t.Errorf("agent turn: digits %q, want 9*", got)
	}
	if got := a.Digits("L") + "|" + a.Digits("R"); got != "5|9*" {
		t.Errorf("digits per channel %q, want 5|9*", got)
	}
	if want := tl[0].StartMs + 200; tl[0].EndMs != want {
		t.Errorf("dtmf-only turn ends at %d ms, want %d (100 ms on, 100 ms off)", tl[0].EndMs, want)
	}
	if tl[0].DTMF != "5" || tl[1].DTMF != "9*" {
		t.Errorf("timeline dtmf = %q, %q", tl[0].DTMF, tl[1].DTMF)
	}
}

func TestMixer_AC5_mulawG711Reference(t *testing.T) {
	for _, tc := range []struct {
		pcm  int16
		code byte
	}{{0, 0xFF}, {-1, 0x7F}, {32767, 0x80}, {-32768, 0x00}} {
		if got := mulawEncode(tc.pcm); got != tc.code {
			t.Errorf("encode(%d) = %#02x, want %#02x", tc.pcm, got, tc.code)
		}
	}
	for _, tc := range []struct {
		code byte
		pcm  int16
	}{{0xFF, 0}, {0x7F, 0}, {0x80, 32124}, {0x00, -32124}} {
		if got := mulawDecode(tc.code); got != tc.pcm {
			t.Errorf("decode(%#02x) = %d, want %d", tc.code, got, tc.pcm)
		}
	}
	for s := -32768; s <= 32767; s++ {
		rt := int(mulawDecode(mulawEncode(int16(s))))
		tol := int(math.Abs(float64(s)))/16 + 8
		if d := rt - s; d > tol && s < 32124 || -d > tol && s > -32124 {
			t.Fatalf("round trip of %d gave %d, error %d over %d", s, rt, d, tol)
		}
	}
	for u := 0; u < 256; u++ {
		if u == 0x7F {
			continue
		}
		if back := mulawEncode(mulawDecode(byte(u))); back != byte(u) {
			t.Fatalf("code %#02x decodes and encodes to %#02x", u, back)
		}
	}
}

func TestMixer_AC5_goldenWAVHeader(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16"}, caller(common.VoiceTurn{Text: "a"}))
	w, _, _ := mustBuild(t, sc, map[int]Clip{0: {Format: WAVFormat, SampleRate: 8000, Channels: 1, Data: make([]byte, 320)}})
	// 3000 ms lead-in + 160 samples = 24160 samples = 96640 data bytes.
	const golden = "52494646" + "a4790100" + "57415645" + "666d7420" + "10000000" + "0100" + "0200" +
		"401f0000" + "007d0000" + "0400" + "1000" + "64617461" + "80790100"
	if got := hex.EncodeToString(w.Bytes[:44]); got != golden {
		t.Errorf("header\n got %s\nwant %s", got, golden)
	}
	if len(w.Bytes) != 44+96640 {
		t.Errorf("file is %d bytes, want %d", len(w.Bytes), 44+96640)
	}
	if w.Samples != 24160 || w.Packets != 151 || w.DurationMs != 3020 {
		t.Errorf("samples %d packets %d duration %d ms, want 24160, 151, 3020", w.Samples, w.Packets, w.DurationMs)
	}
}

func TestMixer_AC5_buildIsDeterministic(t *testing.T) {
	sc, clips := esEnScenario(t, &common.VoiceAudio{HangupOffsetMs: 500})
	a, _, _ := mustBuild(t, sc, clips)
	b, _, _ := mustBuild(t, sc, clips)
	if sha256.Sum256(a.Bytes) != sha256.Sum256(b.Bytes) {
		t.Error("two builds of the same input differ")
	}
}

func TestMixer_AC5_clipsAreConvertedToMono8k(t *testing.T) {
	// 100 ms of a constant at 16 kHz, then the same as stereo with opposite channels.
	const_ := make([]int16, 1600)
	for i := range const_ {
		const_[i] = 1000
	}
	sc := scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 20}, caller(common.VoiceTurn{Text: "a"}))
	_, tl, _ := mustBuild(t, sc, map[int]Clip{0: riffClip(16000, 1, const_)})
	if tl[0].EndMs-tl[0].StartMs != 100 {
		t.Errorf("16 kHz clip of 100 ms spans %d ms after conversion", tl[0].EndMs-tl[0].StartMs)
	}

	opp := make([]int16, 1600)
	for i := range opp {
		opp[i] = int16(1000 * (1 - 2*(i%2)))
	}
	got, err := decodeClip(riffClip(8000, 2, opp))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 800 {
		t.Fatalf("stereo clip gave %d frames, want 800", len(got))
	}
	for _, v := range got {
		if v != 0 {
			t.Fatalf("opposite channels average to %d, want 0", v)
		}
	}
	if _, err := decodeClip(Clip{Format: "mp3", Data: []byte{1, 2}}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("mp3 clip: err = %v, want ErrInvalid", err)
	}
	if _, err := decodeClip(Clip{Format: WAVFormat, Data: []byte("RIFF....WAVEjunk")}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("broken RIFF: err = %v, want ErrInvalid", err)
	}
}

func TestMixer_AC5_invalidInputIsRejected(t *testing.T) {
	ok := rawTone(440, 200, 8000)
	one := func(turn common.VoiceTurn) common.VoiceScenario { return scenario(nil, turn) }
	for name, tc := range map[string]struct {
		sc    common.VoiceScenario
		clips map[int]Clip
	}{
		"no turns":              {scenario(nil), nil},
		"unknown party":         {one(common.VoiceTurn{Party: "bot", Text: "a"}), map[int]Clip{0: ok}},
		"missing clip":          {one(caller(common.VoiceTurn{Text: "a"})), nil},
		"clip for no turn":      {one(caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok, 3: ok}},
		"negative clip index":   {one(caller(common.VoiceTurn{Text: "a"})), map[int]Clip{-1: ok}},
		"bad dtmf digit":        {one(caller(common.VoiceTurn{DTMF: "1E"})), nil},
		"negative gap":          {one(caller(common.VoiceTurn{Text: "a", GapMs: -1})), map[int]Clip{0: ok}},
		"sample rate":           {scenario(&common.VoiceAudio{SampleRate: 16000}, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok}},
		"codec":                 {scenario(&common.VoiceAudio{Codec: "opus"}, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok}},
		"same channel":          {scenario(&common.VoiceAudio{Channels: common.VoiceChannels{Caller: "L", Agent: "L"}}, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok}},
		"channel name":          {scenario(&common.VoiceAudio{Channels: common.VoiceChannels{Caller: "M"}}, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok}},
		"negative lead-in":      {scenario(&common.VoiceAudio{LeadInMs: -5}, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: ok}},
		"empty clip":            {one(caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: {Format: WAVFormat}}},
		"call too long":         {one(caller(common.VoiceTurn{Text: "a", StartMs: MaxDurationMs})), map[int]Clip{0: ok}},
		"clip is not pcm16 WAV": {one(caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: {Format: "wav-mulaw", Data: []byte{1}}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := Build(context.Background(), tc.sc, tc.clips)
			if !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestMixer_AC5_cancelledContextStopsBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := Build(ctx, scenario(nil, caller(common.VoiceTurn{Text: "a"})), map[int]Clip{0: rawTone(440, 100, 8000)})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestMixer_AC5_analyzeSilenceMapAndFormatChecks(t *testing.T) {
	sc := scenario(&common.VoiceAudio{Codec: "pcm16", LeadInMs: 1000},
		caller(common.VoiceTurn{Text: "a"}), caller(common.VoiceTurn{Text: "b", GapMs: 1000}),
	)
	_, tl, a := mustBuild(t, sc, map[int]Clip{0: rawTone(440, 500, 8000), 1: rawTone(440, 500, 8000)})
	sil := a.Channels[0].Silence
	want := []Span{{0, tl[0].StartMs}, {tl[0].EndMs, tl[1].StartMs}}
	if len(sil) != 2 {
		t.Fatalf("silence map %+v, want 2 spans like %+v", sil, want)
	}
	for i, s := range sil {
		if s.StartMs < want[i].StartMs-PacketMs || s.StartMs > want[i].StartMs+PacketMs || s.EndMs < want[i].EndMs-PacketMs || s.EndMs > want[i].EndMs+PacketMs {
			t.Errorf("span %d = %+v, want about %+v", i, s, want[i])
		}
	}
	if len(a.Channels[1].Silence) != 1 || a.Channels[1].FirstSoundMs != -1 || a.Channels[1].RMSdBFS != SilenceFloorDBFS {
		t.Errorf("the unused channel is %+v, want one silent span and no sound", a.Channels[1])
	}
	if a.Channels[0].FirstSoundMs < 1000 {
		t.Errorf("first sound at %d ms", a.Channels[0].FirstSoundMs)
	}
	if a.RMSdBFS("X", 0, 100) != SilenceFloorDBFS || a.RMSdBFS("L", 5000000, 6000000) != SilenceFloorDBFS {
		t.Error("an unknown channel or a window past the end must report the floor")
	}

	mono := riffClip(8000, 1, make([]int16, 100))
	if _, err := Analyze(mono.Data); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("mono WAV: err = %v, want ErrInvalid", err)
	}
	if _, err := Analyze([]byte("nope")); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("garbage: err = %v, want ErrInvalid", err)
	}
	wide := riffClip(8000, 2, make([]int16, 100))
	wide.Data[34] = 24
	if _, err := Analyze(wide.Data); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("24-bit WAV: err = %v, want ErrInvalid", err)
	}
}

func TestMixer_AC5_fileNameAndEvidenceStore(t *testing.T) {
	for in, want := range map[string]string{
		"greeting":         "test_files/greeting.wav",
		"greeting.wav":     "test_files/greeting.wav",
		"  12345 glossary": "test_files/12345-glossary.wav",
		"../etc/passwd":    "test_files/etc-passwd.wav",
		"a_b-c.d":          "test_files/a_b-c.d.wav",
	} {
		got, err := FileName(in)
		if err != nil || got != want {
			t.Errorf("FileName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "..", "///"} {
		if _, err := FileName(in); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("FileName(%q): err = %v, want ErrInvalid", in, err)
		}
	}

	sc := scenario(nil, caller(common.VoiceTurn{Text: "a"}))
	w, _, _ := mustBuild(t, sc, map[int]Clip{0: rawTone(440, 200, 8000)})
	ev := fakes.NewEvidence()
	run := common.Run{ID: "01RUN", ProjectID: "01PRJ", TicketRef: "FQA-1", Pass: 1}
	ref, err := Store(context.Background(), ev, run, "greeting", w)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if ref.Kind != EvidenceKind || !strings.HasSuffix(ref.Key, "/test_files/greeting.wav") || ref.Bytes != int64(len(w.Bytes)) {
		t.Errorf("ref = %+v", ref)
	}
	rc, err := ev.Open(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	got, _ := io.ReadAll(rc)
	if !bytes.Equal(got, w.Bytes) {
		t.Error("stored bytes differ from the WAV")
	}
	if _, err := Store(context.Background(), ev, run, "", w); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty name: err = %v, want ErrInvalid", err)
	}
	if _, err := Store(context.Background(), ev, run, "x", WAV{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty WAV: err = %v, want ErrInvalid", err)
	}
	meta := w.Meta("test_files/greeting.wav")
	if meta.Filename != "test_files/greeting.wav" || meta.Packets != w.Packets || meta.LengthSec != w.AudioLengthSec() {
		t.Errorf("meta = %+v", meta)
	}
}

func TestMixer_AC5_portPassesTheMixerConformanceSuite(t *testing.T) {
	portstest.MixerSuite(t, func() ports.Mixer { return Port{} })

	clip, err := Port{RouteLeadInMs: 1000}.Build(context.Background(),
		scenario(nil, caller(common.VoiceTurn{Text: "a"})), []common.AudioClip{rawTone(440, 500, 8000)})
	if err != nil {
		t.Fatal(err)
	}
	if clip.Channels != 2 || clip.SampleRate != 8000 || clip.Format != WAVFormat || clip.DurationMs != 1500 {
		t.Errorf("clip = %+v, want stereo 8 kHz wav-pcm16 of 1500 ms (route lead-in 1000 + 500)", clip)
	}
	if _, err := (Port{}).Build(context.Background(), scenario(nil, caller(common.VoiceTurn{Text: "a"})), nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no clips: err = %v, want ErrInvalid", err)
	}
}
