package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		// Newlines would end the annotation early.
		fmt.Printf("::error::%s\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error()))
		reason := reasonUnreadable
		if r, ok := errors.AsType[*refusal](err); ok {
			reason = r.reason
		}
		if werr := writeOutput("reason", reason); werr != nil {
			fmt.Printf("::error::%s\n", werr)
		}
		os.Exit(1)
	}
}

// writeOutput appends key=value to the file named by GITHUB_OUTPUT, if there is one.
func writeOutput(key, value string) error {
	out := os.Getenv("GITHUB_OUTPUT")
	if out == "" {
		return nil
	}
	f, err := os.OpenFile(out, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s=%s\n", key, value); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func run() error {
	version, ref, sha := os.Getenv("VERSION"), os.Getenv("GITHUB_REF"), os.Getenv("GITHUB_SHA")
	api := &client{
		base:  strings.TrimRight(envOr("GITHUB_API_URL", "https://api.github.com"), "/"),
		repo:  os.Getenv("GITHUB_REPOSITORY"),
		token: os.Getenv("GITHUB_TOKEN"),
		http:  &http.Client{Timeout: 30 * time.Second},
	}
	if api.repo == "" || api.token == "" || sha == "" {
		return fmt.Errorf("GITHUB_REPOSITORY, GITHUB_TOKEN and GITHUB_SHA must be set")
	}
	err := decide(version, ref,
		func() (bool, error) { return api.tagExists(version) },
		func() ([]checkRun, error) { return api.checkRuns(sha) })
	if err != nil {
		return err
	}
	fmt.Printf("%s may be tagged on %s: all required checks succeeded\n", version, sha)
	return writeOutput("tag", version)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type client struct {
	base, repo, token string
	http              *http.Client
}

func (c *client) get(path string, v any) error {
	req, err := http.NewRequest(http.MethodGet, c.base+"/repos/"+c.repo+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", path, resp.Status)
	}
	return json.Unmarshal(body, v)
}

// tagExists asks the remote; matching-refs is a prefix match, so v1.2.3 also returns v1.2.30.
func (c *client) tagExists(version string) (bool, error) {
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := c.get("/git/matching-refs/tags/"+url.PathEscape(version), &refs); err != nil {
		return false, err
	}
	for _, r := range refs {
		if r.Ref == "refs/tags/"+version {
			return true, nil
		}
	}
	return false, nil
}

func (c *client) checkRuns(sha string) ([]checkRun, error) {
	var all []checkRun
	for page := 1; ; page++ {
		var res struct {
			Total int        `json:"total_count"`
			Runs  []checkRun `json:"check_runs"`
		}
		path := fmt.Sprintf("/commits/%s/check-runs?filter=all&per_page=100&page=%d", url.PathEscape(sha), page)
		if err := c.get(path, &res); err != nil {
			return nil, err
		}
		all = append(all, res.Runs...)
		if len(res.Runs) == 0 || len(all) >= res.Total {
			return all, nil
		}
	}
}
