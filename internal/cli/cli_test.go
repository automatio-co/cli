package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/automatio-co/cli/internal/api"
	"github.com/automatio-co/cli/internal/auth"
)

const madeUpKey = "aut_FAKE_madeUp"

// fake is a stand-in for the API that answers from a list per path.
type fake struct {
	*httptest.Server
	mu      sync.Mutex
	answers map[string][]answer
	calls   []call
}

type answer struct {
	status int
	body   string
	header map[string]string
}

type call struct {
	path, key, agent string
	body             map[string]any
}

func newFake(t *testing.T, answers map[string][]answer) *fake {
	t.Helper()
	f := &fake{answers: answers}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		c := call{path: r.Method + " " + r.URL.Path, key: r.Header.Get("Authorization"), agent: r.Header.Get("User-Agent")}
		_ = json.Unmarshal(raw, &c.body)
		f.calls = append(f.calls, c)
		list := f.answers[c.path]
		if len(list) == 0 {
			t.Errorf("unexpected call %s", c.path)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		next := list[0]
		if len(list) > 1 {
			f.answers[c.path] = list[1:]
		}
		for name, value := range next.header {
			w.Header().Set(name, value)
		}
		w.WriteHeader(next.status)
		_, _ = io.WriteString(w, next.body)
	}))
	t.Cleanup(f.Close)
	return f
}

type result struct {
	code     int
	out, err string
	pauses   []time.Duration
}

type option func(*app)

func runWith(t *testing.T, ctx context.Context, f *fake, args []string, options ...option) result {
	t.Helper()
	var out, errOut bytes.Buffer
	var r result
	a := &app{in: strings.NewReader(""), out: &out, err: &errOut, loadKey: func() (string, string, error) { return madeUpKey, auth.FromEnv, nil }}
	a.client = func(key string) *api.Client {
		c := api.New(key, "automatio-cli/test")
		if f != nil {
			c.BaseURL = f.URL
		}
		c.Pause = func(ctx context.Context, d time.Duration) error {
			r.pauses = append(r.pauses, d)
			return ctx.Err()
		}
		return c
	}
	for _, o := range options {
		o(a)
	}
	r.code = a.run(ctx, args)
	r.out, r.err = out.String(), errOut.String()
	return r
}

func run(t *testing.T, f *fake, args ...string) result {
	t.Helper()
	return runWith(t, context.Background(), f, args)
}

func has(t *testing.T, where, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%s = %q, want it to contain %q", where, text, want)
	}
}

func code(t *testing.T, r result, want int) {
	t.Helper()
	if r.code != want {
		t.Errorf("exit code = %d, want %d (stderr %q)", r.code, want, r.err)
	}
}

const start, get = "POST /api/v1/agent", "GET /api/v1/agent/t1"

var started = []answer{{202, `{"jobId":"t1","status":"running"}`, nil}}

func TestRunWaitsAndPrintsOnlyTheResult(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started, get: {
		{200, `{"jobId":"t1","status":"running","creditsSpent":2}`, nil},
		{200, `{"jobId":"t1","status":"completed","creditsSpent":12.5,"result":"The answer"}`, nil},
	}})
	r := run(t, f, "run", "Find", "it", "--model", "m1", "--continue", "t0")
	code(t, r, exitOK)
	if r.out != "The answer\n" {
		t.Errorf("stdout = %q", r.out)
	}
	has(t, "stderr", r.err, "12.5 credits")
	has(t, "stderr", r.err, "t1")
	body := f.calls[0].body
	if body["goal"] != "Find it" || body["model"] != "m1" || body["conversationId"] != "t0" {
		t.Errorf("body = %v", body)
	}
	if key, _ := body["idempotencyKey"].(string); len(key) != 36 {
		t.Errorf("idempotencyKey = %q", key)
	}
	if f.calls[0].key != "Bearer "+madeUpKey || f.calls[0].agent != "automatio-cli/test" {
		t.Errorf("headers = %+v", f.calls[0])
	}
}

func TestStartIsRepeatedWithTheSameKey(t *testing.T) {
	f := newFake(t, map[string][]answer{start: {
		{429, `{"error":"slow down"}`, map[string]string{"Retry-After": "7"}}, {502, `<html>`, nil}, started[0],
	}, get: {{200, `{"jobId":"t1","status":"completed","result":"ok"}`, nil}}})
	r := run(t, f, "run", "x")
	code(t, r, exitOK)
	if r.pauses[0] != 7*time.Second {
		t.Errorf("first pause = %s, want the 7 s the API asked for", r.pauses[0])
	}
	first := f.calls[0].body["idempotencyKey"]
	if first != f.calls[1].body["idempotencyKey"] || first != f.calls[2].body["idempotencyKey"] {
		t.Error("a repeated start must keep its idempotency key, or it starts a second task")
	}
	g := newFake(t, map[string][]answer{start: started, get: {{200, `{"jobId":"t1","status":"completed","result":"ok"}`, nil}}})
	run(t, g, "run", "x")
	if first == g.calls[0].body["idempotencyKey"] {
		t.Error("a new run must get a new idempotency key")
	}
}

func TestStatusesBecomeExitCodes(t *testing.T) {
	for _, c := range []struct {
		task string
		code int
		says string
	}{
		{`{"jobId":"t1","status":"failed","result":"No page"}`, exitFailed, "failed (0 credits). No page"},
		{`{"jobId":"t1","status":"cancelled"}`, exitFailed, "was cancelled"},
		{`{"jobId":"t1","status":"awaiting_input","awaitingInput":{"kind":"question","input":{"question":"Which one?"}}}`, exitNeedsAnswer, "Which one?"},
		{`{"jobId":"t1","status":"awaiting_input","awaitingInput":{"kind":"approval","input":null}}`, exitNeedsAnswer, "waits for an answer.\n"},
		{`{"jobId":"t1","status":"completed","result":null,"resultWithheld":"google_data"}`, exitFailed, "not given to API keys"},
	} {
		f := newFake(t, map[string][]answer{start: started, get: {{200, c.task, nil}}})
		r := run(t, f, "run", "x")
		code(t, r, c.code)
		has(t, "stderr", r.err, c.says)
		if r.out != "" {
			t.Errorf("stdout = %q, want nothing for %s", r.out, c.task)
		}
	}
}

func TestTimeoutLeavesAWayBack(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started, get: {{200, `{"jobId":"t1","status":"running","creditsSpent":1}`, nil}}})
	r := run(t, f, "run", "x", "--timeout", "30ms")
	code(t, r, exitStillRunning)
	has(t, "stderr", r.err, "automatio get t1 --wait")
}

func TestStoppingLeavesAWayBack(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started, get: {{200, `{"jobId":"t1","status":"running"}`, nil}}})
	ctx, stop := context.WithCancel(context.Background())
	r := runWith(t, ctx, f, []string{"run", "x"}, func(a *app) {
		inner := a.client
		a.client = func(key string) *api.Client {
			c := inner(key)
			c.Pause = func(ctx context.Context, _ time.Duration) error { stop(); return ctx.Err() }
			return c
		}
	})
	code(t, r, exitInterrupted)
	has(t, "stderr", r.err, "automatio get t1 --wait")
}

func TestLostConnectionWhileWaitingLeavesAWayBack(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started, get: {{503, `{"error":"down"}`, nil}}})
	r := run(t, f, "run", "x")
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "automatio get t1 --wait")
}

func TestNoWaitPrintsTheIDAlone(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started})
	r := run(t, f, "run", "--no-wait", "x")
	code(t, r, exitOK)
	if r.out != "t1\n" {
		t.Errorf("stdout = %q", r.out)
	}
}

func TestIDFileIsThereEvenWhenTheTaskFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "id")
	f := newFake(t, map[string][]answer{start: started, get: {{200, `{"jobId":"t1","status":"failed"}`, nil}}})
	code(t, run(t, f, "run", "x", "--id-file", file), exitFailed)
	if id, _ := os.ReadFile(file); string(id) != "t1\n" {
		t.Errorf("file = %q", id)
	}
}

func TestGoalFromAFileAndStandardInput(t *testing.T) {
	f := newFake(t, map[string][]answer{start: started})
	r := runWith(t, context.Background(), f, []string{"run", "--no-wait", "--file", "-", "Sum up"}, func(a *app) { a.in = strings.NewReader("the text\n") })
	code(t, r, exitOK)
	if goal := f.calls[0].body["goal"]; goal != "Sum up\n\nthe text" {
		t.Errorf("goal = %q", goal)
	}
}

func TestJSONIsTheAnswerOfTheAPI(t *testing.T) {
	f := newFake(t, map[string][]answer{get: {{200, `{"jobId":"t1","status":"running","new":1}`, nil}}})
	r := run(t, f, "get", "t1", "--json")
	code(t, r, exitStillRunning)
	var got map[string]any
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || got["new"] != 1.0 {
		t.Errorf("stdout = %q (%v)", r.out, err)
	}
}

func TestOutputFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.md")
	f := newFake(t, map[string][]answer{get: {{200, `{"jobId":"t1","status":"completed","result":"# Report"}`, nil}}})
	r := run(t, f, "get", "t1", "--output", file)
	code(t, r, exitOK)
	if text, _ := os.ReadFile(file); string(text) != "# Report\n" || r.out != "" {
		t.Errorf("file = %q, stdout = %q", text, r.out)
	}
	r = run(t, f, "get", "t1", "--output", filepath.Join(t.TempDir(), "no", "such", "folder"))
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "automatio get t1")
}

func TestATaskIDCannotLeaveItsPath(t *testing.T) {
	f := newFake(t, map[string][]answer{"GET /api/v1/agent/../me": {{404, `{"error":"No such task"}`, nil}}})
	r := run(t, f, "get", "../me")
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "No such task")
}

func TestEscapeSequencesDoNotReachTheTerminal(t *testing.T) {
	f := newFake(t, map[string][]answer{get: {{200, `{"jobId":"t1","status":"completed","result":"a\u001b[2Jb\u009bc\u202ed\te"}`, nil}}})
	r := run(t, f, "get", "t1")
	if r.out != "a[2Jbcd\te\n" {
		t.Errorf("stdout = %q", r.out)
	}
}

func TestRefusalsSayWhatToDo(t *testing.T) {
	f := newFake(t, map[string][]answer{start: {{402, `{"error":"No credits left","remedy":{"action":"Buy credits.","url":"https://automatio.ai/pricing"}}`, nil}}})
	r := run(t, f, "run", "x")
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "No credits left. Buy credits. https://automatio.ai/pricing")
	if len(f.calls) != 1 {
		t.Errorf("%d calls, a refusal must not be repeated", len(f.calls))
	}
	f = newFake(t, map[string][]answer{"GET /api/v1/me": {{401, `{"error":"bad"}`, nil}}})
	has(t, "stderr", run(t, f, "me").err, "automatio login")
}

func TestAToolCallThatRanIsNotRepeated(t *testing.T) {
	f := newFake(t, map[string][]answer{"POST /api/v1/tools/web_read_url": {{500, `{"error":"The page did not answer"}`, nil}}})
	r := run(t, f, "read", "example.com")
	code(t, r, exitFailed)
	if len(f.calls) != 1 {
		t.Errorf("%d calls, but each one costs credits", len(f.calls))
	}
	if f.calls[0].body["url"] != "https://example.com" {
		t.Errorf("url = %v", f.calls[0].body["url"])
	}
}

func TestSearch(t *testing.T) {
	f := newFake(t, map[string][]answer{"POST /api/v1/tools/web_search": {{200, `{"success":true,"data":{"results":[
		{"title":"One","url":"https://one.example","description":"First\nline"},{"title":"Two","url":"https://two.example"}]}}`, nil}}})
	r := run(t, f, "search", "a", "b", "--country", "DE")
	code(t, r, exitOK)
	if r.out != "One\nhttps://one.example\nFirst line\n\nTwo\nhttps://two.example\n" {
		t.Errorf("stdout = %q", r.out)
	}
	if b := f.calls[0].body; b["query"] != "a b" || b["country"] != "de" || b["language"] != nil {
		t.Errorf("body = %v", b)
	}
}

func TestScreenshot(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n0000"
	f := newFake(t, nil)
	f.answers = map[string][]answer{
		"POST /api/v1/tools/web_screenshot": {{200, `{"success":true,"data":{"screenshotUrl":"` + f.URL + `/shot.png"}}`, nil}},
		"GET /shot.png":                     {{200, png, nil}, {200, "<html>no</html>", nil}},
	}
	file := filepath.Join(t.TempDir(), "a.png")
	r := run(t, f, "screenshot", "https://example.com", "-o", file, "--full-page", "--device", "mobile")
	code(t, r, exitOK)
	if saved, _ := os.ReadFile(file); string(saved) != png {
		t.Errorf("file = %q", saved)
	}
	if f.calls[1].key != "" {
		t.Error("the key went to the host of the picture")
	}
	if b := f.calls[0].body; b["fullPage"] != true || b["device"] != "mobile" {
		t.Errorf("body = %v", b)
	}
	r = run(t, f, "screenshot", "https://example.com", "-o", file)
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "did not return a picture")
	if saved, _ := os.ReadFile(file); string(saved) != png {
		t.Error("a failure overwrote the old picture")
	}
	if r = run(t, f, "screenshot", "https://example.com"); r.out != f.URL+"/shot.png\n" {
		t.Errorf("stdout = %q", r.out)
	}
}

func TestWrongUse(t *testing.T) {
	for _, args := range [][]string{{"run"}, {"nonsense"}, {"get"}, {"run", "x", "--nope"}, {"run", "x", "--timeout", "0"},
		{"read", "ftp://example.com"}, {"screenshot", "example.com", "--device", "watch"}, {"search"}} {
		code(t, run(t, nil, args...), exitUsage)
	}
}

func TestMe(t *testing.T) {
	f := newFake(t, map[string][]answer{"GET /api/v1/me": {{200, `{"key":{"name":"ci"},"capabilities":{"tools":{"access":"allowlist","granted":["web_search"]},"agent":{"granted":true,"runBudgetCredits":200}},"limits":{"budgetCredits":3000,"spentCredits":1}}`, nil}}})
	r := run(t, f, "me")
	for _, want := range []string{"ci", "yes, at most 200 credits each", "web_search", "1 credit of 3000 credits"} {
		has(t, "stdout", r.out, want)
	}
}

func TestList(t *testing.T) {
	f := newFake(t, map[string][]answer{"GET /api/v1/agent/jobs": {{200, `{"jobs":[{"jobId":"t1","title":"Find\nit","status":"completed","creditsSpent":3,"createdAt":"2026-12-30T04:00:00Z"}]}`, nil}}})
	has(t, "stdout", run(t, f, "list").out, "Find it")
}

func TestLoginChecksAndKeepsTheKey(t *testing.T) {
	keyring.MockInit()
	isolateConfig(t)
	f := newFake(t, map[string][]answer{"GET /api/v1/me": {{200, `{"key":{"name":"laptop"}}`, nil}}})
	r := runWith(t, context.Background(), f, []string{"login"}, func(a *app) { a.in = strings.NewReader(madeUpKey + "\n") })
	code(t, r, exitOK)
	has(t, "stderr", r.err, "laptop")
	if strings.Contains(r.out+r.err, madeUpKey) {
		t.Error("the key was printed")
	}
	if key, source, err := auth.Load(); key != madeUpKey || source != auth.FromKeyring || err != nil {
		t.Errorf("load = %q, %q, %v", key, source, err)
	}
	code(t, run(t, nil, "logout"), exitOK)
	if _, _, err := auth.Load(); err != auth.ErrNoKey {
		t.Errorf("after logout: %v", err)
	}
	code(t, runWith(t, context.Background(), nil, []string{"login"}, func(a *app) { a.in = strings.NewReader("hunter2") }), exitFailed)
	r = runWith(t, context.Background(), nil, []string{"me"}, func(a *app) { a.loadKey = auth.Load })
	code(t, r, exitFailed)
	has(t, "stderr", r.err, "automatio login")
}

func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, dir)
	}
	t.Setenv(auth.EnvName, "")
}
