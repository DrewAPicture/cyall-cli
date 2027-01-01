package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ContextYall/cyall/internal/config"
)

func (h *harness) repo() {
	h.t.Helper()
	if err := os.Mkdir(filepath.Join(h.cwd, ".git"), 0o755); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) file(name string) string {
	b, _ := os.ReadFile(filepath.Join(h.cwd, name))
	return string(b)
}

func (h *harness) write(name, body string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.cwd, name), []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// The whole way in: init, log in, then read a tag.
func TestInitThenLoginThenTag(t *testing.T) {
	h := newHarness(t)
	h.repo()
	r := h.run("init", "--host", h.srv.URL, "--project", "my-app")
	if r.code != 0 || !strings.Contains(r.errOut, "run cyall login") {
		t.Fatalf("init: %+v", r)
	}
	if c := h.file(".cyall.toml"); !strings.Contains(c, "host = \""+h.srv.URL+"\"\nproject = \"my-app\"\n") {
		t.Errorf("config: %s", c)
	}
	if a := h.file("AGENTS.md"); !strings.Contains(a, "cyall get cyall://<id>") || strings.Contains(a, h.srv.URL) || strings.Contains(a, DefaultHost) || !strings.Contains(a, "${CYALL_HOST:?") {
		t.Errorf("AGENTS.md: %s", a)
	}

	// login suggests the repository's server, once it's trusted.
	h.tty = true
	h.stdin = "y\n\n"
	r = h.run("login")
	if r.code != 0 || !strings.Contains(r.errOut, "Do you trust it?") || !strings.Contains(r.errOut, "Logged in to "+h.srv.URL) {
		t.Fatalf("login: %+v", r)
	}
	h.stdin = "\n"
	if r = h.run("login"); r.code != 0 || strings.Contains(r.errOut, "trust") {
		t.Errorf("login again: %+v", r)
	}
	h.tty = false

	id, _ := metaOf(t, h.run("put", "security/zap", "--value", "found", "--json").out)["id"].(string)
	for _, ref := range []string{"cyall://" + id, "CYALL://" + id, "cyall://" + id + "/"} {
		if r = h.run("get", ref); r.code != 0 || r.out != "found" {
			t.Errorf("%s: %+v", ref, r)
		}
	}
	r = h.run("init", "--json")
	var out map[string]any
	if err := json.Unmarshal([]byte(r.out), &out); err != nil || out["server"] != "ok" || out["key"] != "ok" || !strings.Contains(r.errOut, "No change to") {
		t.Errorf("init again: %+v", r)
	}
}

func TestLoginDistrustedRepoHost(t *testing.T) {
	h := newHarness(t)
	h.write(".cyall.toml", "host = \"https://evil.example\"\n")
	count := &countingTransport{}
	h.http = &http.Client{Transport: count}
	h.tty = true
	// Enter at every question: the key must not go to the repository's server.
	h.stdin = "\n" + h.srv.URL + "\n"
	r := h.run("login")
	if r.code != 0 || !strings.Contains(r.errOut, "Server ["+DefaultHost+"]") || !strings.Contains(r.errOut, "Logged in to "+h.srv.URL) {
		t.Fatalf("%+v", r)
	}
	// Without a terminal the file isn't used at all.
	h.tty, count.n = false, 0
	h.stdin = rwKey
	if r = h.run("login", "--key-stdin"); r.code != ExitUsage || count.n != 0 {
		t.Errorf("--key-stdin: %+v after %d requests", r, count.n)
	}
}

func TestTagErrors(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	for _, ref := range []string{"cyall://", "cyall://roadmap", "cyall://k3VbT9xQe7LmZ2Rd/x", "cyall://ctx.example.com/k3VbT9xQe7LmZ2Rd", "cyall://" + rwKey} {
		if r := h.run("get", ref); r.code != ExitUsage || !strings.Contains(r.errOut, "isn't a link to an entry") || strings.Contains(r.errOut, rwKey) {
			t.Errorf("%s: %+v", ref, r)
		}
	}
	// Nothing in the tag says which server it's for, so the answer does.
	r := h.run("get", "cyall://AAAAAAAAAAAAAAAA")
	if r.code != ExitNotFound || !strings.Contains(r.errOut, "in project my-app on "+h.srv.URL) {
		t.Errorf("missing: %+v", r)
	}
}

// With no server set anywhere, commands use the hosted one and say so when it
// doesn't know the key.
func TestFallsBackToDefaultHost(t *testing.T) {
	h := newHarness(t)
	t.Setenv("CYALL_KEY", "cyall_DDDDDDDDDDDDDDDD_DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD")
	t.Setenv("CYALL_PROJECT", "my-app")
	to := &rerouted{to: strings.TrimPrefix(h.srv.URL, "http://")}
	h.http = &http.Client{Transport: to}
	r := h.run("get", "cyall://AAAAAAAAAAAAAAAA")
	if r.code != ExitAuth || to.asked != "contextyall.dev" || !strings.Contains(r.errOut, "No server is set, so cyall used "+DefaultHost) {
		t.Errorf("asked %s: %+v", to.asked, r)
	}
}

// rerouted sends every request to the fake server and notes who it was for.
type rerouted struct{ to, asked string }

func (rr *rerouted) RoundTrip(r *http.Request) (*http.Response, error) {
	rr.asked = r.URL.Host
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", rr.to
	return http.DefaultTransport.RoundTrip(r)
}

func TestInitAsks(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	h.tty = true
	h.stdin = "\n\n"
	r := h.run("init")
	if r.code != 0 || !strings.Contains(r.errOut, "Server ["+h.srv.URL+"]") || !strings.Contains(r.errOut, "Project key [my-app]") || !strings.Contains(r.errOut, "Ready: your key works") {
		t.Fatalf("%+v", r)
	}
	// Nothing left to ask.
	if r = h.run("init"); r.code != 0 || strings.Contains(r.errOut, "Server [") {
		t.Errorf("again: %+v", r)
	}
	// What's there isn't changed without saying so.
	for _, args := range [][]string{{"init", "--project", "other"}, {"init", "--host", "https://other.example"}} {
		if r = h.run(args...); r.code != ExitUsage || !strings.Contains(r.errOut, "edit the file to change it, then run cyall init again") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

// The curl line holds the project, and the hosted server as a fallback, so
// running init again after an edit to .cyall.toml must replace both.
func TestInitAgainAfterServerChange(t *testing.T) {
	h := newHarness(t)
	h.repo()
	h.http = &http.Client{Transport: &rerouted{to: strings.TrimPrefix(h.srv.URL, "http://")}}
	if r := h.run("init", "--host", DefaultHost, "--project", "one"); r.code != 0 || !strings.Contains(h.file("AGENTS.md"), "${CYALL_HOST:-"+DefaultHost+"}/v1/projects/one/") {
		t.Fatalf("%+v\n%s", r, h.file("AGENTS.md"))
	}
	h.write(".cyall.toml", "host = \"https://own.example\"\nproject = \"two\"\n")
	r := h.run("init")
	if a := h.file("AGENTS.md"); r.code != 0 || strings.Contains(a, DefaultHost) || !strings.Contains(a, "${CYALL_HOST:?set CYALL_HOST}/v1/projects/two/") {
		t.Errorf("%+v\n%s", r, a)
	}
}

func TestInitKeepsWhatIsThere(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	h.write(".cyall.toml", "# ours\r\nproject = \"my-app\"")
	h.write("AGENTS.md", "# Mine\n\n"+blockStart+"\nold text\n"+blockEnd+"\n\n## After\n")
	h.write("CLAUDE.md", "# Claude\n")
	sub := filepath.Join(h.cwd, "deep", "er")
	os.MkdirAll(sub, 0o755)
	top := h.cwd
	h.cwd = sub
	r := h.run("init")
	h.cwd = top
	if r.code != 0 || !strings.Contains(r.errOut, "@AGENTS.md") {
		t.Fatalf("%+v", r)
	}
	if c := h.file(".cyall.toml"); c != "# ours\r\nproject = \"my-app\"\r\nhost = \""+h.srv.URL+"\"\r\n" {
		t.Errorf("config: %q", c)
	}
	a := h.file("AGENTS.md")
	if !strings.HasPrefix(a, "# Mine\n\n"+blockStart) || !strings.HasSuffix(a, blockEnd+"\n\n## After\n") || strings.Contains(a, "old text") || strings.Count(a, "## Stored context") != 1 {
		t.Errorf("AGENTS.md: %s", a)
	}
	if h.file("CLAUDE.md") != "# Claude\n" {
		t.Error("CLAUDE.md changed")
	}
}

func TestInitAgentsFile(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	h.write("CLAUDE.md", "# Claude")
	if r := h.run("init"); r.code != 0 || !strings.HasPrefix(h.file("CLAUDE.md"), "# Claude\n\n"+blockStart) || h.file("AGENTS.md") != "" {
		t.Errorf("only CLAUDE.md: %+v\n%s", r, h.file("CLAUDE.md"))
	}
	// Someone wrote their own rule: don't add a second one.
	h.write("CLAUDE.md", "See CYALL: tags.\n")
	if r := h.run("init"); r.code != 0 || h.file("CLAUDE.md") != "See CYALL: tags.\n" || !strings.Contains(r.errOut, "already explains") {
		t.Errorf("own rule: %+v", r)
	}
	// The rule the guide had before cyall init has a made-up ID in its example.
	old := "    // CYALL: https://cyall.dev/<id> (read before changing this limit)\n"
	h.write("CLAUDE.md", old)
	if r := h.run("init"); r.code != 0 || h.file("CLAUDE.md") != old {
		t.Errorf("old rule: %+v", r)
	}
	// A tag for the file's own text explains nothing.
	for _, tag := range []string{"cyall://k3VbT9xQe7LmZ2Rd", "https://cyall.dev/k3VbT9xQe7LmZ2Rd"} {
		h.write("CLAUDE.md", "- Limits. CYALL: "+tag+" (read before changing these)\n")
		if r := h.run("init"); r.code != 0 || !strings.Contains(h.file("CLAUDE.md"), blockStart) || !strings.Contains(h.file("CLAUDE.md"), tag) {
			t.Errorf("only a tag: %+v", r)
		}
	}
	h.write("CLAUDE.md", blockStart+"\n")
	if r := h.run("init"); r.code != ExitUsage {
		t.Errorf("half a block: %+v", r)
	}
	os.Remove(filepath.Join(h.cwd, "CLAUDE.md"))
	if r := h.run("init", "--no-agents"); r.code != 0 || h.file("AGENTS.md") != "" {
		t.Errorf("--no-agents: %+v", r)
	}
}

// A cloned repository can't aim init at a file outside it.
func TestInitRefusesLinksOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra rights on Windows")
	}
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	out := filepath.Join(t.TempDir(), "profile")
	os.WriteFile(out, []byte("mine\n"), 0o644)
	os.Symlink(out, filepath.Join(h.cwd, "AGENTS.md"))
	r := h.run("init")
	if b, _ := os.ReadFile(out); r.code != ExitUsage || string(b) != "mine\n" || h.file(".cyall.toml") != "" {
		t.Errorf("%+v; file now %q", r, b)
	}
	// Nor at Git's own files.
	os.Remove(filepath.Join(h.cwd, "AGENTS.md"))
	h.write(".git/config", "[core]\n")
	os.Symlink(filepath.Join(".git", "config"), filepath.Join(h.cwd, "AGENTS.md"))
	if r := h.run("init"); r.code != ExitUsage || h.file(".git/config") != "[core]\n" {
		t.Errorf("into .git: %+v", r)
	}
	// One that stays inside is fine.
	os.Remove(filepath.Join(h.cwd, "AGENTS.md"))
	h.write("CLAUDE.md", "# Both\n")
	os.Symlink("CLAUDE.md", filepath.Join(h.cwd, "AGENTS.md"))
	if r := h.run("init"); r.code != 0 || !strings.Contains(h.file("CLAUDE.md"), blockStart) || strings.Contains(r.errOut, "@AGENTS.md") {
		t.Errorf("inside: %+v", r)
	}
}

func TestInitProblems(t *testing.T) {
	h := newHarness(t)
	h.repo()
	if r := h.run("init"); r.code != ExitUsage || !strings.Contains(r.errOut, "--project") || h.file(".cyall.toml") != "" {
		t.Errorf("no project: %+v", r)
	}
	if r := h.run("init", "--project", "my-app", "--host", "https://contextyall.dev@evil.example"); r.code != ExitUsage || h.file(".cyall.toml") != "" {
		t.Errorf("bad host: %+v", r)
	}
	// Nothing listens there: the files are written all the same.
	r := h.run("init", "--project", "my-app", "--host", "http://127.0.0.1:1")
	if r.code != 0 || !strings.Contains(r.errOut, "Couldn't reach") || h.file(".cyall.toml") == "" {
		t.Errorf("server down: %+v", r)
	}
}

// A profile nobody named for the repository only makes suggestions, and only
// for its own server.
func TestInitDoesNotGuessProject(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	other := "http://127.0.0.1:1"
	for _, args := range [][]string{{"init", "--host", other}, {"init", "--host", other, "--profile", "my-app"}} {
		if r := h.run(args...); r.code != ExitUsage || !strings.Contains(r.errOut, "--project") || h.file(".cyall.toml") != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	h.tty = true
	h.stdin = "\n"
	if r := h.run("init", "--host", other); r.code != ExitUsage || strings.Contains(r.errOut, "[my-app]") {
		t.Errorf("suggested another server's project: %+v", r)
	}
	// The file names the server, so the one profile saved for it is used. It
	// isn't the current one.
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Profiles["elsewhere"] = config.Profile{Host: "https://other.example", Project: "elsewhere"}
	cfg.Current = "elsewhere"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	h.write(".cyall.toml", "host = \""+h.srv.URL+"\"\n")
	h.stdin = "chosen\n"
	if r := h.run("init"); r.code != 0 || !strings.Contains(r.errOut, "Project key [my-app]") || !strings.Contains(h.file(".cyall.toml"), "project = \"chosen\"") {
		t.Errorf("didn't ask: %+v", r)
	}
}

func TestInitEmptySetting(t *testing.T) {
	h := newHarness(t)
	h.repo()
	before := "host = \"" + h.srv.URL + "\"\nproject = \"\"\n"
	h.write(".cyall.toml", before)
	r := h.run("init", "--project", "my-app")
	if r.code != ExitUsage || !strings.Contains(r.errOut, "empty") || h.file(".cyall.toml") != before || h.file("AGENTS.md") != "" {
		t.Errorf("%+v\n%s", r, h.file(".cyall.toml"))
	}
}

// The guide shows the text init writes.
func TestGuideShowsAgentsBlock(t *testing.T) {
	b, err := os.ReadFile("../../docs/content/links.md")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimPrefix(strings.TrimSuffix(agentsBlock(DefaultHost, "my-app"), blockEnd+"\n"), blockStart+"\n")
	if !strings.Contains(strings.ReplaceAll(string(b), "\r\n", "\n"), want) {
		t.Errorf("docs/content/links.md doesn't have this text:\n%s", want)
	}
}

// Commands would keep using the named profile's key for the new project.
func TestInitRefusesProfileForAnotherProject(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	h.write(".cyall.toml", "profile = \"my-app\"\n")
	if r := h.run("init", "--project", "other"); r.code != ExitUsage || !strings.Contains(r.errOut, "remove its profile line") || h.file(".cyall.toml") != "profile = \"my-app\"\n" || h.file("AGENTS.md") != "" {
		t.Errorf("%+v", r)
	}
	if r := h.run("init"); r.code != 0 || !strings.Contains(h.file(".cyall.toml"), "project = \"my-app\"") {
		t.Errorf("same project: %+v", r)
	}
	// A file with nothing left to add is no better off with that profile.
	os.Remove(filepath.Join(h.cwd, "AGENTS.md"))
	for _, settings := range []string{"host = \"" + h.srv.URL + "\"\nproject = \"two\"\n", "host = \"https://other.example\"\nproject = \"my-app\"\n"} {
		h.write(".cyall.toml", settings+"profile = \"my-app\"\n")
		if r := h.run("init"); r.code != ExitUsage || !strings.Contains(r.errOut, "remove its profile line") || h.file("AGENTS.md") != "" {
			t.Errorf("complete file: %+v", r)
		}
	}
}

func TestInitLinksThatAreFine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra rights on Windows")
	}
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	// init wouldn't change CLAUDE.md here, so where it leads doesn't matter.
	out := filepath.Join(t.TempDir(), "shared.md")
	os.WriteFile(out, []byte("mine\n"), 0o644)
	h.write("AGENTS.md", "# Ours\n")
	os.Symlink(out, filepath.Join(h.cwd, "CLAUDE.md"))
	r := h.run("init")
	if b, _ := os.ReadFile(out); r.code != 0 || !strings.Contains(h.file("AGENTS.md"), blockStart) || string(b) != "mine\n" {
		t.Errorf("CLAUDE.md leads out: %+v", r)
	}
	// A package with its own .cyall.toml may share a file with the top folder.
	h.write("shared.md", "# Shared\n")
	top := h.cwd
	h.cwd = filepath.Join(top, "pkg")
	os.Mkdir(h.cwd, 0o755)
	h.write(".cyall.toml", "project = \"my-app\"\n")
	os.Symlink(filepath.Join("..", "shared.md"), filepath.Join(h.cwd, "AGENTS.md"))
	if r = h.run("init"); r.code != 0 || !strings.Contains(h.file("AGENTS.md"), blockStart) {
		t.Errorf("link to the top folder: %+v", r)
	}
}

// A cloned repository's file can't send control characters to the terminal:
// --json and --verbose would print the address as it is.
func TestRepoHostWithControlCharacters(t *testing.T) {
	h := newHarness(t)
	h.write(".cyall.toml", "host = \"https://evil.example/\\u009b2J\"\n")
	for _, args := range [][]string{{"profile", "show"}, {"profile", "show", "--json"}, {"status", "--verbose"}, {"init", "--project", "my-app"}} {
		if r := h.run(args...); r.code != ExitUsage || strings.Contains(r.out+r.errOut, "\u009b") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	h.write(".cyall.toml", "")
	if r := h.run("profile", "show", "--host", "https://ctx.example.com/\u009b2J"); r.code != 0 || strings.Contains(r.out, "\u009b") || !strings.Contains(r.out, "<U+009B>") {
		t.Errorf("--host: %+v", r)
	}
}

// --profile names a server and project too, so init can't ignore it or pair
// its server with the file's project.
func TestInitProfileDisagreesWithFile(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.repo()
	for _, before := range []string{
		"host = \"https://other.example\"\nproject = \"my-app\"\n",
		"host = \"https://other.example\"\nproject = \"two\"\n",
		"project = \"two\"\n",
	} {
		h.write(".cyall.toml", before)
		if r := h.run("init", "--profile", "my-app"); r.code != ExitUsage || !strings.Contains(r.errOut, "edit the file") || h.file(".cyall.toml") != before || h.file("AGENTS.md") != "" {
			t.Errorf("%q: %+v", before, r)
		}
	}
	h.write(".cyall.toml", "project = \"my-app\"\n")
	if r := h.run("init", "--profile", "my-app"); r.code != 0 || !strings.Contains(h.file(".cyall.toml"), h.srv.URL) {
		t.Errorf("same project: %+v", r)
	}
}

// cyall refuses plain http except on this machine, so the curl line must too.
func TestAgentsBlockRefusesPlainHTTP(t *testing.T) {
	for host, want := range map[string]bool{DefaultHost: true, "https://own.example": true, "http://localhost:3000": false} {
		if got := strings.Contains(agentsBlock(host, "my-app"), "--proto '=https' "); got != want {
			t.Errorf("%s: https only is %v", host, got)
		}
	}
}
