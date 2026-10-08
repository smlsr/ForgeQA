// Command twowaywrap stands between gotestsum and the voice-mock in the
// integration tests. gotestsum --raw-command accepts only test2json lines, but
// the mock prints the call ids as plain text, so every plain line becomes an
// output event. TWOWAY_REAL names the mock. TWOWAY_OMIT, when set, is an object
// suffix such as _score.json whose files are deleted from the directory of the
// -out argument after the call, which models a route that does not write it.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	real := os.Getenv("TWOWAY_REAL")
	if real == "" {
		fmt.Fprintln(os.Stderr, "twowaywrap: TWOWAY_REAL is not set")
		return 2
	}
	cmd := exec.Command(real, args...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "twowaywrap:", err)
		return 2
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "twowaywrap:", err)
		return 2
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "{") {
			fmt.Println(line)
			continue
		}
		ev, _ := json.Marshal(map[string]string{"Action": "output", "Output": line + "\n"})
		fmt.Println(string(ev))
	}
	code := 0
	if err := cmd.Wait(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			fmt.Fprintln(os.Stderr, "twowaywrap:", err)
			return 2
		}
		code = ee.ExitCode()
	}
	if suffix := os.Getenv("TWOWAY_OMIT"); suffix != "" {
		omit(args, suffix)
	}
	return code
}

func omit(args []string, suffix string) {
	for i, a := range args {
		if a != "-out" || i+1 >= len(args) {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(filepath.Dir(args[i+1]), "*"+suffix))
		for _, f := range files {
			_ = os.Remove(f)
		}
	}
}
