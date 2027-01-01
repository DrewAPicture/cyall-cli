package cli

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/ContextYall/cyall/internal/config"
)

// shortHost is the short address for links to entries on DefaultHost.
const shortHost = "https://cyall.dev"

// tagScheme starts a reference that names no server: cyall://<id> is an entry
// on whichever server the repository or the user's settings name.
const tagScheme = "cyall://"

// entryLink is a link to an entry: a server's address and an entry's public
// ID. The host is empty for cyall://<id>. It only says which entry to read:
// links come from code and comments anyone may have written, so one can't
// change which server a command uses.
type entryLink struct {
	host string
	id   string
}

// isLink reports whether an argument is meant as a link. No entry key looks
// like one: the double slash would be an empty segment.
func isLink(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, tagScheme)
}

func parseLink(s string) (*entryLink, error) {
	// The message doesn't repeat the link, which may hold a password or a key.
	bad := usageErr(fmt.Sprintf("that isn't a link to an entry: those look like %[1]sk3VbT9xQe7LmZ2Rd or %[2]s/k3VbT9xQe7LmZ2Rd", tagScheme, shortHost))
	if len(s) >= len(tagScheme) && strings.EqualFold(s[:len(tagScheme)], tagScheme) {
		// Not url.Parse: the ID sits where a host would, and hosts may lose
		// their letter case.
		id := strings.TrimSuffix(s[len(tagScheme):], "/")
		if !entryID.MatchString(id) {
			return nil, bad
		}
		return &entryLink{id: id}, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || config.HasKeyText(s) || u.RawQuery != "" || u.Fragment != "" {
		return nil, bad
	}
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	i := strings.LastIndex(path, "/")
	if u.Hostname() == "" || i < 0 || !entryID.MatchString(path[i+1:]) {
		return nil, bad
	}
	l := &entryLink{host: canonicalHost(u.Scheme + "://" + u.Host + path[:i]), id: path[i+1:]}
	if l.host == canonicalHost(shortHost) {
		l.host = canonicalHost(DefaultHost)
	}
	return l, nil
}

// checkHost refuses a link to another server than the one in use. Looking its
// ID up here would only say "not found", which hides the real problem. The
// message repeats nothing from the link, which may hold a secret, and doesn't
// suggest switching to its server: anyone may have written the link, and
// that could hand its server an API key.
func (l *entryLink) checkHost(host string) error {
	if l.host == "" || canonicalHost(host) == l.host {
		return nil
	}
	return usageErr(fmt.Sprintf("the link is for a different server than the one you're using, %s, so nothing was sent. cyall profile show says where that setting comes from", canonicalHost(host)))
}

// canonicalHost puts a server address in one form for comparing: lower-case
// scheme and host, no default port, no trailing slash, and http read as https
// except for this machine, since cyall uses plain http nowhere else.
func canonicalHost(h string) string {
	u, err := url.Parse(h)
	if err != nil {
		return h
	}
	scheme, host, port := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname()), u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if scheme == "http" && !config.IsLoopback(host) {
		scheme = "https"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/")
}
