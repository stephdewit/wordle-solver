//go:build integration

// Black-box tests: build the real API binary, run it as a subprocess and
// talk to it over HTTP. Run with `make test-integration`.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const testVersion = "integration"

var (
	binPath      string
	wordListPath string
	client       = &http.Client{Timeout: 5 * time.Second}
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "wordle-solver-api-it")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)

	binPath = filepath.Join(dir, "wordle-solver-api")
	build := exec.Command("go", "build", "-ldflags", "-X main.version="+testVersion, "-o", binPath, ".")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "building API:", err)
		return 1
	}

	wordListPath, err = filepath.Abs("testdata/words.txt")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return m.Run()
}

type process struct {
	cmd    *exec.Cmd
	output bytes.Buffer
	done   chan error
	stop   sync.Once
}

func (p *process) kill() {
	p.stop.Do(func() {
		p.cmd.Process.Kill()
		<-p.done
	})
}

// startProcess launches the binary with the given env overrides and args.
func startProcess(t *testing.T, env []string, args ...string) *process {
	t.Helper()

	p := &process{cmd: exec.Command(binPath, args...), done: make(chan error, 1)}
	p.cmd.Env = append(os.Environ(), env...)
	p.cmd.Stdout, p.cmd.Stderr = &p.output, &p.output
	if err := p.cmd.Start(); err != nil {
		t.Fatalf("starting API: %v", err)
	}
	go func() { p.done <- p.cmd.Wait() }()

	t.Cleanup(func() {
		p.kill()
		if t.Failed() {
			t.Logf("API output:\n%s", p.output.String())
		}
	})
	return p
}

// startAPI runs the API on a free port and waits until it answers.
func startAPI(t *testing.T, args ...string) string {
	t.Helper()

	port := freePort(t)
	p := startProcess(t, []string{"PORT=" + port, "WORDLIST=" + wordListPath}, args...)
	baseURL := "http://127.0.0.1:" + port

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-p.done:
			p.done <- err // let kill() observe the exit too
			t.Fatalf("API exited during startup: %v", err)
		default:
		}

		resp, err := client.Get(baseURL + "/suggestions/info")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return baseURL
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("API did not become ready in time")
	return ""
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func do(t *testing.T, method, url, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decoding %q: %v", data, err)
	}
	return v
}

func TestInfo(t *testing.T) {
	url := startAPI(t)

	resp, data := do(t, http.MethodGet, url+"/suggestions/info", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %q", resp.StatusCode, data)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}

	got := decode[InfoResponse](t, data)
	// testdata/words.txt has 14 valid lowercase 5-letter words; "Paris",
	// "abc" and "toolong" must be skipped.
	want := InfoResponse{Version: testVersion, Length: 5, Words: 14}
	if got != want {
		t.Errorf("info = %+v, want %+v", got, want)
	}
}

func TestSuggest(t *testing.T) {
	url := startAPI(t)

	tests := []struct {
		name      string
		body      string
		wantTotal int
		wantWords []string // full candidate list, order-insensitive; nil to skip
	}{
		{
			name:      "no guesses returns top 10 of all words",
			body:      `{"g":[]}`,
			wantTotal: 14,
		},
		{
			name:      "green letters narrow candidates",
			body:      `{"g":[{"w":"chore","r":"--!!!"}]}`,
			wantTotal: 3,
			wantWords: []string{"snore", "spore", "store"},
		},
		{
			name:      "successive guesses combine",
			body:      `{"g":[{"w":"chore","r":"--!!!"},{"w":"spore","r":"!-!!!"}]}`,
			wantTotal: 2,
			wantWords: []string{"snore", "store"},
		},
		{
			name:      "no candidates left",
			body:      `{"g":[{"w":"crane","r":"!!!!-"}]}`,
			wantTotal: 0,
			wantWords: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, data := do(t, http.MethodPost, url+"/suggestions", tt.body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %q", resp.StatusCode, data)
			}

			got := decode[SuggestResponse](t, data)
			if got.Total != tt.wantTotal {
				t.Errorf("total = %d, want %d", got.Total, tt.wantTotal)
			}
			if want := min(10, tt.wantTotal); len(got.Suggestions) != want {
				t.Errorf("got %d suggestions, want %d", len(got.Suggestions), want)
			}
			if len(got.Probes) > 10 {
				t.Errorf("got %d probes, want at most 10", len(got.Probes))
			}
			if tt.wantWords != nil {
				s := slices.Sorted(slices.Values(got.Suggestions))
				if !slices.Equal(s, tt.wantWords) {
					t.Errorf("suggestions = %v, want %v", s, tt.wantWords)
				}
			}
		})
	}
}

func TestSuggestRejectsBadInput(t *testing.T) {
	url := startAPI(t)

	tooMany := `{"g":[` + strings.Repeat(`{"w":"crane","r":"-----"},`, 20) + `{"w":"crane","r":"-----"}]}`

	tests := []struct {
		name string
		body string
	}{
		{"malformed JSON", `{"g":`},
		{"word too short", `{"g":[{"w":"cran","r":"-----"}]}`},
		{"uppercase word", `{"g":[{"w":"CRANE","r":"-----"}]}`},
		{"result too long", `{"g":[{"w":"crane","r":"------"}]}`},
		{"invalid result symbol", `{"g":[{"w":"crane","r":"--x--"}]}`},
		{"too many guesses", tooMany},
		{"body over 4KB", `{"g":[],"x":"` + strings.Repeat("a", 5000) + `"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, data := do(t, http.MethodPost, url+"/suggestions", tt.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (body %q)", resp.StatusCode, data)
			}
		})
	}
}

func TestRouting(t *testing.T) {
	url := startAPI(t)

	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/suggestions", http.StatusMethodNotAllowed},
		{http.MethodPost, "/suggestions/info", http.StatusMethodNotAllowed},
		{http.MethodHead, "/suggestions/info", http.StatusOK},
		{http.MethodOptions, "/suggestions", http.StatusMethodNotAllowed},
		{http.MethodGet, "/nope", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			resp, _ := do(t, tt.method, url+tt.path, "")
			if resp.StatusCode != tt.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.want)
			}
			if h := resp.Header.Get("Access-Control-Allow-Origin"); h != "" {
				t.Errorf("unexpected CORS header %q without -cors", h)
			}
		})
	}
}

func TestCORS(t *testing.T) {
	url := startAPI(t, "-cors")

	t.Run("preflight", func(t *testing.T) {
		resp, _ := do(t, http.MethodOptions, url+"/suggestions", "")
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("status = %d, want 204", resp.StatusCode)
		}
		for header, want := range map[string]string{
			"Access-Control-Allow-Origin":  "*",
			"Access-Control-Allow-Methods": "GET, POST, OPTIONS",
			"Access-Control-Allow-Headers": "Content-Type",
		} {
			if got := resp.Header.Get(header); got != want {
				t.Errorf("%s = %q, want %q", header, got, want)
			}
		}
	})

	t.Run("actual request", func(t *testing.T) {
		resp, _ := do(t, http.MethodPost, url+"/suggestions", `{"g":[]}`)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
		}
	})
}

func TestFailsWithoutWordList(t *testing.T) {
	p := startProcess(t, []string{"PORT=" + freePort(t), "WORDLIST=/nonexistent/words"})

	select {
	case err := <-p.done:
		p.done <- err
		if err == nil {
			t.Fatal("API exited successfully, want failure")
		}
		if !strings.Contains(p.output.String(), "failed to load word list") {
			t.Errorf("output does not mention word list:\n%s", p.output.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("API kept running without a word list")
	}
}
