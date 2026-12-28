// Command updater is the program of the test releases in route_test.go. It updates itself and records every
// step it runs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"golang.org/x/crypto/ssh"
)

var version string

type config struct {
	API, Key, Record, Manpage string
	// Transition and Continue say, by version, how that step ends; Pending lists the versions with a pending
	// transition.
	Transition, Continue map[string]string
	Pending              []string
}

func main() {
	var c config
	data, err := os.ReadFile(os.Getenv("SAMPLE_CONFIG"))
	check(err)
	check(json.Unmarshal(data, &c))
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c.Key))
	check(err)
	executable, err := os.Executable()
	check(err)
	client := &selfupdate.Client{
		RepositoryAPI: c.API, CurrentVersion: version, MinimumVersion: "v1.0.0",
		ArchiveName: func(v string) string { return "sample_" + v + "_linux_amd64.tar.gz" },
		UserAgent:   "sample/1", Namespace: "sample-release", SignatureAsset: "checksums.txt.example.sig",
		TrustedKeys: []ssh.PublicKey{key}, ProgramName: "sample", Executable: executable,
		Companions:       []selfupdate.Companion{{Entry: "share/man/man1/sample.1", Path: c.Manpage}},
		TransitionArgs:   []string{"transition"},
		TransitionStdout: os.Stdout, TransitionStderr: os.Stderr,
		ContinueArgs: []string{"continue"},
		TransitionPending: func(context.Context) (bool, error) {
			return slices.Contains(c.Pending, version), nil
		},
	}
	args := os.Args[2:]
	record(c.Record, append([]string{version, os.Args[1]}, args[:min(len(args), 2)]...))
	switch os.Args[1] {
	case "transition":
		end(c.Transition[version])
	case "continue":
		mode := c.Continue[version]
		if mode == "wrong version" {
			client.CurrentVersion = "v1.0.0"
		} else if mode != "exit after" {
			end(mode)
		}
		result, err := client.Continue(context.Background(), args)
		check(err)
		fmt.Println("reached", result.Latest)
		if mode == "exit after" {
			os.Exit(3)
		}
	case "update":
		result, err := client.Update(context.Background())
		check(err)
		fmt.Println("updated", result.Latest)
	}
}

func end(mode string) {
	switch mode {
	case "":
	case "failed":
		os.Exit(1)
	case "reverted":
		os.Exit(selfupdate.ExitTransitionReverted)
	case "silent":
		os.Exit(0)
	case "hang":
		time.Sleep(time.Minute)
	default:
		panic("unknown mode " + mode)
	}
}

func record(name string, words []string) {
	file, err := os.OpenFile(filepath.Clean(name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	check(err)
	_, err = file.WriteString(strings.Join(words, " ") + "\n")
	check(err)
	check(file.Close())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
