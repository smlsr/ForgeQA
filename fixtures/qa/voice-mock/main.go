// Command voice-mock is a fake of the ADDI `twoway` tool. It takes the flags of the real binary,
// reads the WAV and the template, writes the four artifacts TRANSCRIPT, STATS, QA and SCORE next to
// -out for -bucket disk, prints TransactionID, ServerCID and ClientCID, evaluates the template
// against the artifacts and exits 0 when every test passes and 1 when one fails.
// FIXTURE_BUG=1 makes the SCORE artifact violate its Range checks so the run fails.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var version = "0.1.0"

type options struct {
	gotest                                   bool
	listen, out, dest, wav, bucket, template string
	showVersion                              bool
	mkwav                                    string
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	var o options
	fs := flag.NewFlagSet("voice-mock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&o.gotest, "gotest", false, "emit gotestsum JSONL events")
	fs.StringVar(&o.listen, "listen", ":5080", "local SIP listen address")
	fs.StringVar(&o.out, "out", "output", "recording filename prefix; artifacts are written next to it")
	fs.StringVar(&o.dest, "dest", "", "destination SIP URI (required)")
	fs.StringVar(&o.wav, "wav", "", "WAV to play after answer")
	fs.StringVar(&o.bucket, "bucket", "", "artifact bucket; only \"disk\" is supported")
	fs.StringVar(&o.template, "template", "", "template JSON")
	fs.BoolVar(&o.showVersion, "version", false, "print the version and exit")
	fs.StringVar(&o.mkwav, "mkwav", "", "write a one-second silent WAV to this path and exit (selftest helper)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	switch {
	case o.showVersion:
		fmt.Fprintf(stdout, "voice-mock %s\n", version)
		return 0
	case o.mkwav != "":
		if err := os.WriteFile(o.mkwav, silentWAV(8000), 0o600); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	case o.dest == "":
		fmt.Fprintln(stderr, "voice-mock: -dest is required")
		return 2
	}
	return call(o, stdout, stderr)
}

func call(o options, stdout, stderr io.Writer) int {
	wav, err := readWAV(o.wav)
	if err != nil {
		fmt.Fprintln(stderr, "voice-mock:", err)
		return 2
	}
	var tpl template
	if o.template != "" {
		raw, err := os.ReadFile(o.template)
		if err == nil {
			err = json.Unmarshal(raw, &tpl)
		}
		if err != nil {
			fmt.Fprintln(stderr, "voice-mock: template:", err)
			return 2
		}
	}
	ids := newIDs(wav, o.dest, tpl.Name)
	fmt.Fprintf(stdout, "TransactionID: %s\nServerCID: %s\nClientCID: %s\n", ids.TransactionID, ids.ServerCID, ids.ClientCID)
	if o.bucket == "" || o.template == "" {
		fmt.Fprintln(stderr, "voice-mock: warning: -bucket or -template missing, connectivity-only run, assertions skipped")
		return 0
	}
	if o.bucket != "disk" {
		fmt.Fprintf(stderr, "voice-mock: bucket %q is not supported, use -bucket disk\n", o.bucket)
		return 2
	}
	arts := buildArtifacts(ids, os.Getenv("FIXTURE_BUG") == "1")
	if err := arts.write(filepath.Dir(o.out), ids.TransactionID); err != nil {
		fmt.Fprintln(stderr, "voice-mock:", err)
		return 1
	}
	return report(tpl, arts, ids, o.gotest, stdout)
}

func report(tpl template, arts artifacts, ids ids, gotest bool, w io.Writer) int {
	failed := 0
	emit := func(action, test, output string) {
		if gotest {
			b, _ := json.Marshal(map[string]string{"Time": time.Now().UTC().Format(time.RFC3339Nano), "Action": action, "Test": test, "Output": output})
			fmt.Fprintln(w, string(b))
		}
	}
	for _, tc := range tpl.Tests {
		emit("run", tc.Name, "")
		have, ok := tc.evaluate(arts, ids)
		if ok {
			emit("pass", tc.Name, "")
			if !gotest {
				fmt.Fprintf(w, "--- PASS: %s\n", tc.Name)
			}
			continue
		}
		failed++
		msg := fmt.Sprintf("Have: %s Expected: %s %s", have, tc.Operation, tc.Expected)
		emit("output", tc.Name, msg+"\n")
		emit("fail", tc.Name, "")
		if !gotest {
			fmt.Fprintf(w, "--- FAIL: %s\n    %s\n", tc.Name, msg)
		}
	}
	if failed > 0 {
		fmt.Fprintf(w, "FAIL: %d of %d tests failed\n", failed, len(tpl.Tests))
		return 1
	}
	fmt.Fprintf(w, "PASS: %d tests\n", len(tpl.Tests))
	return 0
}

func readWAV(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 44 || !strings.HasPrefix(string(raw[:4]), "RIFF") || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a RIFF/WAVE file", path)
	}
	return raw, nil
}
