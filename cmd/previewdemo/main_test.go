package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func write(t *testing.T, name string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, []byte("<p>invented</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestShowsTheFile(t *testing.T) {
	file := write(t, "a page.html")
	ctx, cancel := context.WithCancel(context.Background())
	out, in := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := run(ctx, []string{file}, in)
		in.Close()
		done <- err
	}()
	lines := bufio.NewReader(out)
	first, err := lines.ReadString('\n')
	if err != nil {
		t.Fatalf("no address: %v, %v", err, <-done)
	}
	go func() { _, _ = io.Copy(io.Discard, lines) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Get(strings.TrimSpace(strings.TrimPrefix(first, "Open ")))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if !strings.HasPrefix(string(body), "<p>invented</p>") {
		t.Errorf("%d %q", res.StatusCode, body)
	}
}

func TestExplainsRefusals(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	page := write(t, "page.html")
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, "exactly one file"},
		{[]string{page + ".missing"}, "cannot show the file"},
		{[]string{filepath.Dir(page)}, "is not a file"},
		{[]string{write(t, ".env")}, "is hidden"},
		{[]string{"-port", port, page}, "is in use"},
	} {
		err := run(context.Background(), tt.args, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: %v, want %q", tt.args, err, tt.want)
		}
	}
}
