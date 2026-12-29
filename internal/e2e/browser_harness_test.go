package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jakesmd/hobnob/internal/browser"
)

// browserTimeout bounds every wait of a played browser, so a snapshot that
// never comes fails the test instead of hanging it.
const browserTimeout = 15 * time.Second

// Browser plays the browser a --browser run opened: it subscribes to the page's
// SSE stream, reads its snapshots and POSTs its actions. A failed check ends
// the goroutine it runs in, which cancels the run.
type Browser struct {
	t     *testing.T
	base  string
	token string
	dir   string

	interrupt func()
}

func newBrowser(t *testing.T, opened, dir string) *Browser {
	t.Helper()
	parsed, err := url.Parse(opened)
	if err != nil {
		t.Errorf("OpenBrowser got %q: %v", opened, err)
		runtime.Goexit()
	}
	return &Browser{t: t, base: parsed.Scheme + "://" + parsed.Host, token: parsed.Query().Get("token"), dir: dir}
}

// portArg is the value of --port in args, empty without one.
func portArg(args []string) string {
	for i, arg := range args {
		if arg == "--port" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// awaitPort reports whether port on 127.0.0.1 accepted a connection before
// ran closed or browserTimeout passed.
func awaitPort(port string, ran <-chan struct{}) bool {
	deadline := time.Now().Add(browserTimeout)
	for time.Now().Before(deadline) {
		if conn, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
			_ = conn.Close()
			return true
		}
		select {
		case <-ran:
			return false
		case <-time.After(10 * time.Millisecond):
		}
	}
	return false
}

// Fail ends the played browser with a failed test.
func (b *Browser) Fail(format string, args ...any) {
	b.t.Helper()
	b.fail(format, args...)
}

func (b *Browser) fail(format string, args ...any) {
	b.t.Helper()
	b.t.Errorf(format, args...)
	runtime.Goexit()
}

// Address is the host and port the page was opened on.
func (b *Browser) Address() string { return strings.TrimPrefix(b.base, "http://") }

// Release creates the file in the run's directory that a fixture's command is
// waiting for.
func (b *Browser) Release(name string) {
	b.t.Helper()
	if err := os.WriteFile(filepath.Join(b.dir, name), nil, 0o644); err != nil {
		b.fail("release %s: %v", name, err)
	}
}

// Wait blocks until a fixture's command has created the named file in the
// run's directory.
func (b *Browser) Wait(name string) {
	b.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(b.dir, name)); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	b.fail("the command never created %s", name)
}

// WaitLate is Wait followed by a pause that lets a run with nothing left to
// wait for end, so a page opened after it is a late one.
func (b *Browser) WaitLate(name string) {
	b.t.Helper()
	b.Wait(name)
	time.Sleep(50 * time.Millisecond)
}

// Get requests path with the given token (the right one is b's own) and
// returns the status and body.
func (b *Browser) Get(path, token string) (int, string) {
	b.t.Helper()
	return b.do(http.MethodGet, path, token, nil)
}

// GetWith requests path with the right token and the given headers; a "Host"
// entry sets the request's Host.
func (b *Browser) GetWith(path string, headers map[string]string) int {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), browserTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.base+path+"?token="+url.QueryEscape(b.token), nil)
	if err != nil {
		b.fail("GET %s: %v", path, err)
	}
	for name, value := range headers {
		if name == "Host" {
			req.Host = value
			continue
		}
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.fail("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

// Post sends the named action with body as JSON, with the right token.
func (b *Browser) Post(action string, body any) int {
	b.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		b.fail("marshal %v: %v", body, err)
	}
	status, _ := b.do(http.MethodPost, "/actions/"+action, b.token, data)
	return status
}

// Added is the page's reply to asking hobnob to add text to an open multi
// prompt.
type Added struct {
	// ID is the entry's handle, nil when none was made: 0 is a handle too.
	ID *int `json:"id"`
	// Text is the entry as it counts; absent for a secret.
	Text string `json:"text"`
	// Option is the option the text named, when it named one.
	Option string `json:"option"`
	// Refusal is why the text was refused, in the reply's own words.
	Refusal string `json:"refusal"`
	// Raw is the reply as sent.
	Raw string
}

// Add asks hobnob to rule on text typed into the open prompt's entry field.
func (b *Browser) Add(promptID int, text string) Added {
	b.t.Helper()
	data, err := json.Marshal(map[string]any{"id": promptID, "text": text})
	if err != nil {
		b.fail("marshal: %v", err)
	}
	status, body := b.do(http.MethodPost, "/actions/add", b.token, data)
	if status != http.StatusOK {
		b.fail("add status = %d: %s", status, body)
	}
	var reply Added
	if err := json.Unmarshal([]byte(body), &reply); err != nil {
		b.fail("add reply %q: %v", body, err)
	}
	reply.Raw = body
	return reply
}

// Rule asks hobnob whether value can be sent as the open prompt's answer,
// and gives why not.
func (b *Browser) Rule(promptID int, value any) string {
	b.t.Helper()
	data, err := json.Marshal(map[string]any{"id": promptID, "value": value})
	if err != nil {
		b.fail("marshal: %v", err)
	}
	status, body := b.do(http.MethodPost, "/actions/rule", b.token, data)
	if status != http.StatusOK {
		b.fail("rule status = %d: %s", status, body)
	}
	var reply struct {
		Refusal string `json:"refusal"`
	}
	if err := json.Unmarshal([]byte(body), &reply); err != nil {
		b.fail("rule reply %q: %v", body, err)
	}
	return reply.Refusal
}

// Interrupt is CTRL+C in the terminal that started hobnob.
func (b *Browser) Interrupt() { b.interrupt() }

// Token is the secret the page was opened with.
func (b *Browser) Token() string { return b.token }

func (b *Browser) do(method, path, token string, body []byte) (int, string) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), browserTimeout)
	defer cancel()
	target := b.base + path
	if token != "" {
		target += "?token=" + url.QueryEscape(token)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		b.fail("%s %s: %v", method, path, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.fail("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var text strings.Builder
	_, _ = bufio.NewReader(resp.Body).WriteTo(&text)
	return resp.StatusCode, text.String()
}

// Tab is one open page: an SSE subscription.
type Tab struct {
	b      *Browser
	cancel context.CancelFunc
	events *bufio.Scanner
	body   interface{ Close() error }
}

// Open subscribes to the page's stream, as a tab loading the page would.
func (b *Browser) Open() *Tab {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), browserTimeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.base+"/events?token="+url.QueryEscape(b.token), nil)
	if err != nil {
		cancel()
		b.fail("open tab: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		b.fail("open tab: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		resp.Body.Close()
		b.fail("open tab: status %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(nil, 1<<20)
	return &Tab{b: b, cancel: cancel, events: scanner, body: resp.Body}
}

// Close drops the connection, as closing the tab does.
func (t *Tab) Close() {
	t.cancel()
	_ = t.body.Close()
}

// Until reads snapshots until one satisfies done, and returns it.
func (t *Tab) Until(done func(browser.Snapshot) bool) browser.Snapshot {
	t.b.t.Helper()
	var last browser.Snapshot
	for t.events.Scan() {
		data, ok := strings.CutPrefix(t.events.Text(), "data: ")
		if !ok {
			continue
		}
		var snap browser.Snapshot
		if err := json.Unmarshal([]byte(data), &snap); err != nil {
			t.b.fail("bad snapshot %q: %v", data, err)
		}
		if last = snap; done(snap) {
			return snap
		}
	}
	t.b.fail("stream ended before the wanted snapshot; last one: %+v", last)
	return last
}

// Screen reads snapshots until one shows screen.
func (t *Tab) Screen(screen string) browser.Snapshot {
	t.b.t.Helper()
	return t.Until(func(s browser.Snapshot) bool { return s.Screen == screen })
}

// Closed reports whether the page closes the stream after what was already
// sent, as it does for a replaced tab.
func (t *Tab) Closed() bool {
	t.b.t.Helper()
	for t.events.Scan() {
	}
	return t.events.Err() == nil
}
