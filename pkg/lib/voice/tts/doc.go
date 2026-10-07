// Package tts turns text into speech for the voice pipeline.
//
// One Synthesizer interface sits in front of four backends: Google
// Text-to-Speech, Deepgram Aura, Azure Speech and a deterministic mock. The
// Engine wraps a backend with everything the pipeline needs the same way for
// all of them: voice selection per language and party from voices.yaml, a
// content-addressed clip cache in the object store, retries on 429 and 5xx,
// conversion to 8 kHz mono PCM16, a work-ledger entry per paid synthesis and
// logs that never carry the text at info level or any credential.
package tts
