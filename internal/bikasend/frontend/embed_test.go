package frontend

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- the WebSocket handshake (RFC 6455) defines Sec-WebSocket-Accept with SHA-1.
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BikaSolution/bikasend/internal/bikasend/core"
	"github.com/BikaSolution/bikasend/pkg/sigv4"
)

// bridge stands in for the Wails runtime: window.go.api.App.X(...) becomes POST /__call/X.
// TOKEN is a per-run secret; the custom header also forces a CORS preflight for other origins.
const bridge = `window.go = { api: { App: new Proxy({}, { get: (_, method) => async (...args) => {
  const r = await fetch('/__call/' + method, { method: 'POST', headers: { 'X-Bridge-Token': 'TOKEN' }, body: JSON.stringify(args) });
  const out = await r.json();
  if (out.error) throw out.error;
  return out.result;
} }) } };`

const uiSpec = `{
  "openapi": "3.0.0",
  "info": {"title": "UI test API", "version": "1"},
  "servers": [{"url": "BACKEND"}],
  "components": {"securitySchemes": {"key": {"type": "apiKey", "in": "header", "name": "X-API-Key"}}},
  "security": [{"key": []}],
  "paths": {"/items/{id}": {"get": {"summary": "Get an item", "tags": ["items"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "string"}}], "responses": {"200": {"description": "ok"}}}},
    "/orders": {"post": {"summary": "Create an order", "tags": ["orders"], "responses": {"201": {"description": "created"}},
      "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {"note": {"type": "string"}, "status": {"type": "string", "enum": ["new", "paid"]}}}}}}}}}
}`

type noAWS struct{}

func (noAWS) Path() string { return "" }
func (noAWS) Identity(context.Context, string) (string, error) {
	return "", errors.New("no aws in tests")
}
func (noAWS) SignIn(context.Context, string) error { return errors.New("no aws in tests") }
func (noAWS) Secrets(context.Context, string, string, []string) (map[string]string, error) {
	return nil, errors.New("no aws in tests")
}
func (noAWS) Parameters(context.Context, string, string, []string) (map[string]string, error) {
	return nil, errors.New("no aws in tests")
}
func (noAWS) Credentials(context.Context, string) (sigv4.Credentials, error) {
	return sigv4.Credentials{}, errors.New("no aws in tests")
}

func chromePath() string {
	if p := os.Getenv("BIKASEND_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "headless-shell"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	if runtime.GOOS == "darwin" {
		if p := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// callLog records the bridge calls, to explain a failing UI step.
type callLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *callLog) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
}

func (l *callLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// serveCall runs one bound method on the real core service, the way Wails would. It answers only
// the test's own page: the per-run token and a same-origin fetch.
func serveCall(svc *core.Service, log *callLog, token string) http.HandlerFunc {
	ctxType := reflect.TypeFor[context.Context]()
	errType := reflect.TypeFor[error]()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Bridge-Token") != token || r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		method := strings.TrimPrefix(r.URL.Path, "/__call/")
		reply := func(result any, err error) {
			out := map[string]any{"result": result}
			if err != nil {
				out["error"] = err.Error()
				log.add(method + ": " + err.Error())
			} else {
				log.add(method)
			}
			_ = json.NewEncoder(w).Encode(out)
		}
		m := reflect.ValueOf(svc).MethodByName(method)
		if !m.IsValid() {
			reply(nil, errors.New("not available in UI tests"))
			return
		}
		var raw []json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			reply(nil, err)
			return
		}
		args := []reflect.Value{}
		for t := range m.Type().Ins() {
			if t == ctxType {
				args = append(args, reflect.ValueOf(context.Background()))
				continue
			}
			v := reflect.New(t)
			if len(raw) > 0 {
				if err := json.Unmarshal(raw[0], v.Interface()); err != nil {
					reply(nil, err)
					return
				}
				raw = raw[1:]
			}
			args = append(args, v.Elem())
		}
		var result any
		var err error
		for _, o := range m.Call(args) {
			if o.Type().Implements(errType) {
				if !o.IsNil() {
					err, _ = reflect.TypeAssert[error](o)
				}
				continue
			}
			result = o.Interface()
		}
		reply(result, err)
	}
}

// devtools is a minimal Chrome DevTools Protocol client on the standard library: one page, JSON
// over a WebSocket. It keeps the UI test free of third-party modules and browser downloads.
type devtools struct {
	cmd     *exec.Cmd
	conn    net.Conn
	br      *bufio.Reader
	mu      sync.Mutex
	nextID  int
	pending map[int]chan cdpReply
	errs    []string
}

type cdpReply struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// startChrome runs headless Chrome with a fresh profile and its background networking off.
func startChrome(t *testing.T, chrome string) *devtools {
	t.Helper()
	// Chrome's helper processes outlive Kill and keep writing; t.TempDir would then fail the test.
	profile, err := os.MkdirTemp("", "bikasend-chrome-") //nolint:usetesting // see above
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(chrome, "--headless=new", "--no-sandbox", "--disable-gpu", "--remote-debugging-port=0", // #nosec G204 -- the test's own browser path.
		"--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--disable-extensions",
		"--disable-background-networking", "--disable-sync", "--disable-component-update", "--disable-default-apps",
		"--window-size=1280,900", "about:blank")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		// Chrome's helper processes can still be writing; a leftover temp profile is harmless.
		time.Sleep(200 * time.Millisecond)
		_ = os.RemoveAll(profile)
	})

	found := make(chan string, 1)
	exited := make(chan struct{})
	var mu sync.Mutex
	var lines []string
	go func() {
		defer close(exited)
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			mu.Lock()
			if len(lines) < 50 {
				lines = append(lines, sc.Text())
			}
			mu.Unlock()
			if _, ws, ok := strings.Cut(sc.Text(), "DevTools listening on "); ok {
				found <- ws
			}
		}
	}()
	chromeLog := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(lines, "\n")
	}
	var browserWS string
	// Chrome can start slowly on a busy CI runner while the other packages run with -race.
	select {
	case browserWS = <-found:
	case <-exited:
		t.Fatalf("Chrome stopped before its DevTools server started:\n%s", chromeLog())
	case <-time.After(60 * time.Second):
		t.Fatalf("Chrome did not start its DevTools server in 60s:\n%s", chromeLog())
	}
	u, err := url.Parse(browserWS)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get("http://" + u.Host + "/json/list")
	if err != nil {
		t.Fatal(err)
	}
	var targets []struct {
		Type string `json:"type"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	err = json.NewDecoder(resp.Body).Decode(&targets)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range targets {
		if tg.Type == "page" {
			d := &devtools{cmd: cmd, pending: map[int]chan cdpReply{}}
			if err := d.dial(tg.WS); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = d.conn.Close() })
			go d.read()
			return d
		}
	}
	t.Fatal("Chrome has no page target")
	return nil
}

// dial opens the WebSocket (RFC 6455) to a page target.
func (d *devtools) dial(ws string) error {
	u, err := url.Parse(ws)
	if err != nil {
		return err
	}
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		return err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	key := base64.StdEncoding.EncodeToString(raw)
	_, _ = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", u.RequestURI(), u.Host, key)
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return err
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) // #nosec G401 -- fixed by RFC 6455.
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		return fmt.Errorf("websocket handshake: %s", resp.Status)
	}
	d.conn, d.br = conn, br
	return nil
}

// write sends one masked text frame, as a WebSocket client must.
func (d *devtools) write(msg []byte) error {
	hdr := []byte{0x81}
	switch n := len(msg); {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n <= 0xffff:
		hdr = append(hdr, 0x80|126)
		hdr = binary.BigEndian.AppendUint16(hdr, uint16(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	mask := make([]byte, 4)
	if _, err := rand.Read(mask); err != nil {
		return err
	}
	body := make([]byte, len(msg))
	for i := range msg {
		body[i] = msg[i] ^ mask[i%4]
	}
	_, err := d.conn.Write(append(append(hdr, mask...), body...))
	return err
}

// read routes replies to their callers and records page exceptions until the socket closes.
func (d *devtools) read() {
	var msg []byte
	for {
		head := make([]byte, 2)
		if _, err := io.ReadFull(d.br, head); err != nil {
			return
		}
		n := uint64(head[1] & 0x7f)
		switch n {
		case 126:
			b := make([]byte, 2)
			if _, err := io.ReadFull(d.br, b); err != nil {
				return
			}
			n = uint64(binary.BigEndian.Uint16(b))
		case 127:
			b := make([]byte, 8)
			if _, err := io.ReadFull(d.br, b); err != nil {
				return
			}
			n = binary.BigEndian.Uint64(b)
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(d.br, payload); err != nil {
			return
		}
		switch op := head[0] & 0x0f; {
		case op == 0x8:
			return // close
		case op >= 0x9:
			continue // ping or pong: no message data
		}
		msg = append(msg, payload...)
		if head[0]&0x80 == 0 {
			continue // more fragments follow
		}
		var m struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			cdpReply
		}
		if json.Unmarshal(msg, &m) == nil {
			d.mu.Lock()
			if ch, ok := d.pending[m.ID]; ok && m.ID != 0 {
				delete(d.pending, m.ID)
				ch <- m.cdpReply
			} else if m.Method == "Runtime.exceptionThrown" {
				d.errs = append(d.errs, string(m.Params))
			}
			d.mu.Unlock()
		}
		msg = nil
	}
}

func (d *devtools) call(method string, params any) (json.RawMessage, error) {
	d.mu.Lock()
	d.nextID++
	id := d.nextID
	ch := make(chan cdpReply, 1)
	d.pending[id] = ch
	d.mu.Unlock()
	msg, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	err = d.write(msg)
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, r.Error.Message)
		}
		return r.Result, nil
	case <-time.After(30 * time.Second):
		return nil, fmt.Errorf("%s: no reply", method)
	}
}

// eval runs JS in the page and decodes its value into out (nil to ignore), awaiting promises.
func (d *devtools) eval(expr string, out any) error {
	raw, err := d.call("Runtime.evaluate", map[string]any{"expression": expr, "awaitPromise": true, "returnByValue": true})
	if err != nil {
		return err
	}
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if r.Exception != nil {
		return fmt.Errorf("%s: %s", expr, r.Exception.Text)
	}
	if out == nil || len(r.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(r.Result.Value, out)
}

// TestUI drives the real frontend against the real core in headless Chrome: open, edit, send.
func TestUI(t *testing.T) {
	chrome := chromePath()
	if chrome == "" || testing.Short() {
		t.Skip("no Chrome or Chromium found; set BIKASEND_CHROME to run the UI test")
	}

	var mu sync.Mutex
	var gotKey, gotPath string
	var sends int
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotKey = r.Header.Get("X-API-Key")
		gotPath = r.URL.Path
		sends++
		n := sends
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Echo", "yes")
		if n == 3 {
			// Past MAX_DIFF_LINES in app.js once pretty-printed: one line per item.
			_, _ = fmt.Fprintf(w, "[%s1]", strings.Repeat("1,", 3500))
			return
		}
		_, _ = fmt.Fprintf(w, `[{"id": %d}]`, n)
	}))
	defer backend.Close()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "openapi.json"), []byte(strings.ReplaceAll(uiSpec, "BACKEND", backend.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := core.NewService(core.Options{Version: "dev", ConfigDir: t.TempDir(), AWS: func(string) core.AWS { return noAWS{} }, Client: http.DefaultClient})

	dist, err := fs.Sub(Assets, "dist")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(dist))
	calls := &callLog{}
	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		t.Fatal(err)
	}
	token := fmt.Sprintf("%x", tok)
	mux.Handle("/__call/", serveCall(svc, calls, token))
	app := httptest.NewServer(mux)
	defer app.Close()

	d := startChrome(t, chrome)
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	call := func(step, method string, params any) {
		t.Helper()
		_, err := d.call(method, params)
		must(step, err)
	}
	// waitFor polls a JS expression until it is true.
	waitFor := func(step, expr string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			var ok bool
			if err := d.eval(expr, &ok); err == nil && ok {
				return
			}
			if time.Now().After(deadline) {
				var text string
				_ = d.eval(`document.body.innerText.slice(0, 1500)`, &text)
				d.mu.Lock()
				errs := strings.Join(d.errs, "\n")
				d.mu.Unlock()
				t.Fatalf("%s: timed out waiting for %s\n--- bridge calls:\n%s\n--- JS exceptions:\n%s\n--- page text:\n%s", step, expr, calls, errs, text)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	// clickText clicks the button under scope whose text is exactly text.
	clickText := func(step, scope, text string) {
		t.Helper()
		var ok bool
		must(step, d.eval(fmt.Sprintf(`(() => { const b = [...document.querySelectorAll(%q)].find((e) => e.textContent.trim() === %q); if (b) b.click(); return !!b; })()`, scope+" button", text), &ok))
		if !ok {
			t.Fatalf("%s: no %q button in %s", step, text, scope)
		}
	}
	// typeInto focuses a field and types text the way a keyboard would, firing input events.
	typeInto := func(step, selector, text string) {
		t.Helper()
		must(step, d.eval(fmt.Sprintf(`document.querySelector(%q).focus()`, selector), nil))
		call(step, "Input.insertText", map[string]any{"text": text})
	}

	call("watch for page errors", "Runtime.enable", nil)
	call("enable page events", "Page.enable", nil)
	call("install the Go bridge", "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": strings.Replace(bridge, "TOKEN", token, 1)})
	call("load the app", "Page.navigate", map[string]any{"url": app.URL})
	// start() runs on load, which can come late in CI: open the folder only after it has run.
	waitFor("the app starts with the bridge", `!!document.querySelector('#open') && typeof openFolder === 'function' && !!window.go && state.ws !== null`)
	rootJSON, _ := json.Marshal(root)
	must("open the folder", d.eval(fmt.Sprintf("openFolder(%s)", rootJSON), nil))
	waitFor("the operations are listed", `document.querySelectorAll('button.op').length === 2`)
	shownPaths := `[...document.querySelectorAll('button.op .path')].map((p) => p.textContent).join()`
	clickText("filter on POST", ".method-filter", "POST")
	waitFor("only POST shows", shownPaths+` === '/orders' && document.querySelector('.match-count').textContent === '1 of 2 operations'`)
	clickText("clear the method filter", ".method-filter", "POST")
	waitFor("both show again", `document.querySelectorAll('button.op').length === 2 && !document.querySelector('.match-count')`)
	filterBy := func(step, text string) {
		must(step, d.eval(fmt.Sprintf(`(() => { const i = document.querySelector('input[aria-label="Filter operations"]'); i.value = %q; i.dispatchEvent(new Event('input')); })()`, text), nil))
	}
	filterBy("paste a URL", "http://localhost:8080/api/items/7?full=1")
	waitFor("the URL finds its operation", shownPaths+` === '/items/{id}'`)
	filterBy("clear the filter", "")
	waitFor("the filter clears", `document.querySelectorAll('button.op').length === 2`)
	must("open the operation", d.eval(`document.querySelector('button.op').click()`, nil))

	// Text size: Ctrl + = grows it and saves the setting; Ctrl + 0 resets it.
	key := func(step, k, code string, vk int) {
		t.Helper()
		call(step, "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": k, "code": code, "windowsVirtualKeyCode": vk, "modifiers": 2})
		call(step, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": k, "code": code, "windowsVirtualKeyCode": vk, "modifiers": 2})
	}
	key("grow the text", "=", "Equal", 187)
	waitFor("the text grows", `getComputedStyle(document.documentElement).getPropertyValue('--fs').trim() === '14px'`)
	if got := svc.Workspace().Settings.FontSize; got != 14 {
		t.Errorf("saved font size = %d, want 14", got)
	}
	key("reset the text", "0", "Digit0", 48)
	waitFor("the text resets", `getComputedStyle(document.documentElement).getPropertyValue('--fs').trim() === '13px'`)

	waitFor("Copy as offers every format", `[...document.querySelectorAll('#request select.export option')].map((o) => o.value).join() === ',curl,powershell,httpie,fetch,python'`)

	var url string
	must("read the URL", d.eval(`document.querySelector('#request input.url').value`, &url))
	if url != "{{baseUrl}}/items/{id}" {
		t.Errorf("URL = %q, want {{baseUrl}}/items/{id}", url)
	}
	waitFor("the empty path param is marked apart from variables", `(() => { const m = [...document.querySelectorAll('.urlbar .hl mark')]; return m.length === 2 && m[0].className === 'ok' && m[1].className === 'param unfilled' && m[1].textContent === '{id}'; })()`)
	// The marks sit under the input's text: a param mark is exactly as tall as a variable's.
	waitFor("the param mark is the size of its text", `(() => { const [v, p] = [...document.querySelectorAll('.urlbar .hl mark')].map((m) => m.getBoundingClientRect()); return v.height > 0 && p.height === v.height && p.top === v.top; })()`)
	waitFor("the version shows in the top bar", `document.querySelector('#versionBtn').textContent === 'dev' && !document.querySelector('#versionBtn').classList.contains('update')`)
	must("check for updates", d.eval(`document.querySelector('#versionBtn').click()`, nil))
	waitFor("a dev build says it does not check", `document.querySelector('#toast').textContent === 'This build does not check for updates.'`)

	must("open settings", d.eval(`document.querySelector('#settingsBtn').click()`, nil))
	waitFor("the subscription box is ticked", `(() => { const l = document.querySelector('#dialog label.gag'); return !!l && l.querySelector('input').checked; })()`)
	must("try to untick it", d.eval(`document.querySelector('#dialog label.gag input').click()`, nil))
	waitFor("it flashes and stays ticked", `(() => { const l = document.querySelector('#dialog label.gag'); return l.classList.contains('nope') && l.querySelector('input').checked; })()`)
	// The ads box runs from the pointer; cornered in the top-left, it jumps back to its slot.
	must("try to share data", d.eval(`document.querySelector('#dialog label.ads input').click()`, nil))
	waitFor("the ads box runs and stays unticked", `(() => { const b = document.querySelector('#dialog input.shy'); return b.classList.contains('fleeing') && !b.checked; })()`)
	must("chase it into the corner", d.eval(`(() => {
		const b = document.querySelector('#dialog input.shy');
		for (let i = 0; i < 100 && b.classList.contains('fleeing'); i++) {
			const x = parseFloat(b.style.left);
			const y = parseFloat(b.style.top);
			document.dispatchEvent(new PointerEvent('pointermove', { clientX: x + 20, clientY: y + 20 }));
		}
	})()`, nil))
	waitFor("cornered, it is back in its slot", `!document.querySelector('#dialog input.shy').classList.contains('fleeing')`)
	must("tick works on my machine", d.eval(`document.querySelector('#dialog label.machine input').click()`, nil))
	waitFor("it works on yours too", `document.querySelector('#toast').textContent === 'Now also works on yours.'`)
	clickText("close the cookie banner", "#dialog", "Close the cookie banner")
	waitFor("there is no cookie banner", `document.querySelector('#toast').textContent === 'There is no cookie banner. There never was.'`)
	clickText("close settings", "#dialog", "Cancel")
	waitFor("settings close", `!document.querySelector('#dialog').open`)

	// Hover {id} in the URL and set it from its card.
	var paramAt []float64
	must("find the path param", d.eval(`(() => { const r = document.querySelector('.urlbar .hl mark.param').getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`, &paramAt))
	call("move the mouse onto the path param", "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": paramAt[0], "y": paramAt[1]})
	waitFor("the param card says it is empty", `(() => { const c = document.querySelector('.var-card.param'); return !!c && c.querySelector('.vc-name').textContent === '{id}' && c.textContent.includes('empty'); })()`)
	clickText("set it from the card", ".var-card", "Set value")
	must("type the value", d.eval(`(() => { const f = document.querySelector('.var-card .vc-form'); f.querySelector('input').value = '7'; f.requestSubmit(); })()`, nil))
	waitFor("the filled path param", `!document.querySelector('.var-card') && document.querySelector('.urlbar .hl mark.param').className === 'param' && document.querySelector('#request input[aria-label="Value of id"]').value === '7'`)

	clickText("show the request headers", "#request .subtabs", "Headers")
	waitFor("the API key header row", `[...document.querySelectorAll('.headers-edit input[aria-label="Header name"]')].some((i) => i.value === 'X-API-Key')`)

	// The variable is missing: hover its chip, add it from the card as a session secret.
	must("hover the chip", d.eval(`document.querySelector('.chip.missing').dispatchEvent(new MouseEvent('mouseenter'))`, nil))
	waitFor("the card opens", `!!document.querySelector('.var-card.missing')`)
	clickText("add from the card", ".var-card", "Add")
	waitFor("the secret box is ticked for a key", `document.querySelector('.vc-form .vc-check input').checked && document.querySelector('.vc-form input[type=password]') !== null`)
	typeInto("type the value", ".vc-form input[type=password]", "k-123")
	must("save", d.eval(`document.querySelector('.vc-form').requestSubmit()`, nil))
	waitFor("the card closes after saving", `!document.querySelector('.var-card')`)
	if v := findVar(svc, "X-API-Key"); !v.Secret || !v.Resolved || v.Value != "" {
		t.Errorf("saved variable = %+v, want a resolved session secret with no value in the view", v)
	}

	// Hover the highlighted {{X-API-Key}} inside the header value field with a real mouse move.
	var at []float64
	must("find the highlight", d.eval(`(() => { const r = document.querySelector('.headers-edit .hl mark').getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`, &at))
	call("move the mouse onto it", "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": at[0], "y": at[1]})
	waitFor("the card shows a masked secret", `(() => { const c = document.querySelector('.var-card.secret'); return !!c && c.querySelector('.vc-value.masked') !== null && !c.textContent.includes('k-123'); })()`)
	clickText("edit from the card", ".var-card", "Edit")
	waitFor("the edit form has no prefilled secret", `(() => { const i = document.querySelector('.vc-form input[type=password]'); return !!i && i.value === ''; })()`)
	call("cancel with Escape", "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Escape", "code": "Escape", "windowsVirtualKeyCode": 27})
	waitFor("the card closes", `!document.querySelector('.var-card')`)

	must("send", d.eval(`document.querySelector('#sendBtn').click()`, nil))
	waitFor("the response arrives", `document.querySelector('#response .status') !== null && document.querySelector('#response').textContent.includes('200')`)
	mu.Lock()
	if gotKey != "k-123" {
		t.Errorf("the backend got X-API-Key %q, want the saved secret", gotKey)
	}
	if gotPath != "/items/7" {
		t.Errorf("the backend got path %q, want /items/7", gotPath)
	}
	mu.Unlock()
	clickText("show the response headers", "#response .subtabs", "Headers")
	waitFor("the response headers table", `[...document.querySelectorAll('.headers-view th')].some((th) => th.textContent === 'X-Echo')`)

	// Response tools: the backend answers with a new id each time; Diff shows the changed line.
	clickText("open the diff before a second send", "#response .subtabs", "Diff")
	waitFor("no previous response yet", `document.querySelector('#response .notice').textContent.startsWith('No previous response')`)
	must("send again", d.eval(`document.querySelector('#sendBtn').click()`, nil))
	waitFor("the second response", `[...document.querySelectorAll('#response .tree .leaf .n')].some((n) => n.textContent === '2')`)
	clickText("open the diff", "#response .subtabs", "Diff")
	waitFor("the diff marks the changed id", `(() => {
		const lines = (cls) => [...document.querySelectorAll('#response .diff .' + cls)].map((l) => l.textContent.replace(/\s+/g, ' '));
		return lines('del').join() === '- "id": 1' && lines('add').join() === '+ "id": 2';
	})()`)
	clickText("back to the body", "#response .subtabs", "Body")
	must("record the clipboard", d.eval(`(() => {
		const app = window.go.api.App;
		window.go.api.App = new Proxy({}, { get: (_, m) => (m === 'CopyText' ? async (text) => { window.copied = text; } : app[m]) });
	})()`, nil))
	must("copy the path of the id", d.eval(`(() => {
		const leaf = [...document.querySelectorAll('#response .tree .leaf')].find((l) => l.querySelector('.k') && l.querySelector('.k').textContent === '"id"');
		[...leaf.querySelectorAll('.row-tools button')].find((b) => b.textContent === 'Copy path').click();
	})()`, nil))
	waitFor("the path is copied", `window.copied === '$[0].id' && document.querySelector('#toast').textContent === 'Path copied'`)
	must("send a third time", d.eval(`document.querySelector('#sendBtn').click()`, nil))
	waitFor("the big response", `document.querySelector('#response .status') !== null && document.querySelectorAll('#response .tree .leaf').length > 3000`)
	clickText("open the diff of a big body", "#response .subtabs", "Diff")
	waitFor("a body past the line cap is not compared", `document.querySelector('#response .notice').textContent.startsWith('Not compared: a body has more than')`)

	// JSON body: the editor colours keys and suggests the schema's keys, then its enum values.
	must("open the operation with a body", d.eval(`[...document.querySelectorAll('button.op')].find((b) => b.querySelector('.path').textContent === '/orders').click()`, nil))
	waitFor("the body is coloured", `[...document.querySelectorAll('#request .field.json .hl .jk')].some((k) => k.textContent === '"status"')`)
	waitFor("the overlay holds the same text", `(() => { const f = document.querySelector('#request .field.json'); return f.querySelector('.hl').textContent === f.querySelector('textarea').value + '\n'; })()`)
	must("clear the body", d.eval(`(() => { const ta = document.querySelector('#request .field.json textarea'); ta.value = ''; ta.dispatchEvent(new Event('input')); })()`, nil))
	typeInto("start a key", "#request .field.json textarea", `{"st`)
	suggestions := `[...document.querySelectorAll('#complete:not(.hidden) button .mono')].map((b) => b.textContent).join()`
	waitFor("a key suggestion", suggestions+` === 'status'`)
	call("pick it", "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13})
	waitFor("the key and its enum values", `document.querySelector('#request .field.json textarea').value === '{"status": ' && `+suggestions+` === '"new","paid"'`)
	call("close the suggestions", "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Escape", "code": "Escape", "windowsVirtualKeyCode": 27})
	waitFor("the suggestions close", `document.querySelector('#complete').classList.contains('hidden')`)

	// Environments: create one from the drawer, then give it a host.
	must("open the variables drawer", d.eval(`document.querySelector('#varsBtn').click()`, nil))
	waitFor("the environment panel", `!!document.querySelector('.env-panel')`)
	clickText("new environment", ".env-panel", "+ New")
	waitFor("the name field", `!!document.querySelector('#dialog input[aria-label="Environment name"]')`)
	typeInto("name it", `#dialog input[aria-label="Environment name"]`, "staging")
	must("create it", d.eval(`document.querySelector('#dialog form').requestSubmit()`, nil))
	waitFor("staging is selected", `(() => { const s = document.querySelector('.env-panel select'); return !!s && s.value === 'staging'; })()`)
	typeInto("type a host", `.env-panel input[aria-label="Add a host"]`, "api.example.com")
	clickText("save the host", ".env-panel", "Add host")
	waitFor("the host chip", `[...document.querySelectorAll('.host-chip')].some((c) => c.textContent.includes('api.example.com'))`)
	data, err := os.ReadFile(filepath.Join(root, ".bika.json"))
	if err != nil || !strings.Contains(string(data), `"staging"`) || !strings.Contains(string(data), `"api.example.com"`) {
		t.Errorf(".bika.json after the environment editor: %s, %v", data, err)
	}

	// Restart: the page reloads, reopens the folder and gets its tabs back from Go.
	must("save the tabs", d.eval(`saveTabs().then(() => { window.oldPage = true; })`, nil))
	call("restart the page", "Page.reload", nil)
	waitFor("the tabs come back", `(() => {
		const titles = [...document.querySelectorAll('#tabs .tab .title')].map((e) => e.textContent).join();
		const active = document.querySelector('#tabs .tab.active .title');
		return !window.oldPage && titles === 'Get an item,Create an order' && !!active && active.textContent === 'Create an order';
	})()`)
	must("switch to the first tab", d.eval(`document.querySelector('#tabs .tab').click()`, nil))
	waitFor("it keeps its path param", `(() => { const i = document.querySelector('#request input[aria-label="Value of id"]'); return !!i && i.value === '7'; })()`)

	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.errs) > 0 {
		t.Errorf("JavaScript exceptions: %v", d.errs)
	}
}

func findVar(svc *core.Service, name string) (v struct {
	Secret, Resolved bool
	Value            string
}) {
	for _, x := range svc.Workspace().Variables {
		if x.Name == name && x.Active {
			v.Secret, v.Resolved, v.Value = x.Secret, x.Resolved, x.Value
		}
	}
	return v
}
