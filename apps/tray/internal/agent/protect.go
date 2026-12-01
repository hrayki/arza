package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const protectedWhy = "a protected place (keys, passwords, sign-ins, browser profiles, .env files or this tray's own token) that Arza can't reach"

var errProtected = errors.New("that is " + protectedWhy)

var protectedInHome = [][]string{
	{".ssh"},
	{".gnupg"},
	{".aws"},
	{".azure"},
	{".config", "gcloud"},
	{".kube"},
	{".docker"},
	{".netrc"},
	{".npmrc"},
	{".pypirc"},
	{".pgpass"},
	{".vault-token"},
	{".git-credentials"},
	{".cargo", "credentials"},
	{".cargo", "credentials.toml"},
	{".terraform.d", "credentials.tfrc.json"},
	{".gradle", "gradle.properties"},
	{".m2", "settings-security.xml"},
	{".config", "rclone"},
	{".claude", ".credentials.json"},
	{".codex", "auth.json"},
	{".gemini", "oauth_creds.json"},
	{".config", "gh"},
	{".config", "hub"},
	{".config", "op"},
	{".password-store"},
	{".local", "share", "keyrings"},
	{".config", "Bitwarden"},
	{".config", "1Password"},
	{".config", "KeePassXC"},
	{".mozilla"},
	{".thunderbird"},
	{".config", "google-chrome"},
	{".config", "chromium"},
	{".config", "BraveSoftware"},
	{".config", "microsoft-edge"},
	{".config", "vivaldi"},
	{".config", "opera"},
	{"snap", "firefox"},
	{"snap", "chromium"},
	{".var", "app", "org.mozilla.firefox"},
	{".var", "app", "com.google.Chrome"},
	{".var", "app", "org.chromium.Chromium"},
	{".var", "app", "com.brave.Browser"},
	{"Library", "Keychains"},
	{"Library", "Cookies"},
	{"Library", "Application Support", "Google", "Chrome"},
	{"Library", "Application Support", "Chromium"},
	{"Library", "Application Support", "Firefox"},
	{"Library", "Application Support", "BraveSoftware"},
	{"Library", "Application Support", "Microsoft Edge"},
	{"Library", "Application Support", "Arc"},
	{"Library", "Application Support", "Vivaldi"},
	{"Library", "Application Support", "Bitwarden"},
	{"Library", "Application Support", "1Password"},
	{"Library", "Group Containers", "2BUA8C4S2C.com.1password"},
	{"Library", "Safari"},
	{"AppData", "Roaming", "Mozilla"},
	{"AppData", "Local", "Google", "Chrome"},
	{"AppData", "Local", "Microsoft", "Edge"},
	{"AppData", "Local", "BraveSoftware"},
	{"AppData", "Local", "Vivaldi"},
	{"AppData", "Roaming", "Opera Software"},
	{"AppData", "Roaming", "Bitwarden"},
	{"AppData", "Local", "1Password"},
	{"AppData", "Roaming", "Microsoft", "Credentials"},
	{"AppData", "Local", "Microsoft", "Credentials"},
	{"AppData", "Roaming", "Microsoft", "Protect"},
}

var envFile = regexp.MustCompile(`(?i)^\.env(\..+)?$`)

var foldCase = runtime.GOOS != "linux"

type protector struct {
	home  string
	roots []string
	words []protectedWord
}

type protectedWord struct {
	match, shown string
}

func newProtector(home string, extra []string) *protector {
	p := &protector{home: filepath.Clean(home)}
	add := func(path string) {
		path = filepath.Clean(path)
		p.roots = append(p.roots, path)
		if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
			p.roots = append(p.roots, real)
		}
		shown := filepath.ToSlash(path)
		if rel, err := filepath.Rel(p.home, path); err == nil && !strings.HasPrefix(rel, "..") {
			shown = filepath.ToSlash(rel)
			p.words = append(p.words, protectedWord{strings.ToLower(shown), "~/" + shown})
		} else {
			p.words = append(p.words, protectedWord{strings.ToLower(shown), shown})
		}
	}
	for _, parts := range protectedInHome {
		add(filepath.Join(append([]string{p.home}, parts...)...))
	}
	for _, e := range extra {
		if e != "" {
			add(e)
		}
	}
	return p
}

func (p *protector) blocks(path string) bool {
	if envFile.MatchString(filepath.Base(path)) {
		return true
	}
	if foldCase {
		path = strings.ToLower(path)
	}
	for _, r := range p.roots {
		if foldCase {
			r = strings.ToLower(r)
		}
		if path == r || strings.HasPrefix(path, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (p *protector) resolve(given string) (string, error) {
	path := strings.TrimSpace(given)
	switch {
	case path == "" || path == "~":
		path = p.home
	case strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`):
		path = filepath.Join(p.home, path[2:])
	case !filepath.IsAbs(path):
		path = filepath.Join(p.home, path)
	}
	path = filepath.Clean(path)
	real := realPath(path)
	if p.blocks(path) || p.blocks(real) {
		return "", errProtected
	}
	return real, nil
}

func realPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir, rest := path, ""
	for {
		parent := filepath.Dir(dir)
		rest = filepath.Join(filepath.Base(dir), rest)
		if parent == dir {
			return path
		}
		dir = parent
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(real, rest)
		}
	}
}

var secretTools = regexp.MustCompile(`(?i)(^|[\s;&|(` + "`" + `])(` + strings.Join([]string{
	`security\s+(find-generic-password|find-internet-password|dump-keychain|export)`,
	`secret-tool\s+(lookup|search)`,
	`gpg2?\s+.*--export-secret`,
	`pass\s+(show|ls|find|grep|git)`,
	`op\s+(read|item|signin|inject)`,
	`bw\s+(get|list|export|unlock)`,
	`keepassxc-cli`,
	`gh\s+auth\s+token`,
	`cmdkey\s+/list`,
	`vaultcmd`,
}, "|") + `)`)

var envWord = regexp.MustCompile(`(?i)(^|[^a-z0-9._-])\.env(\.[a-z0-9._-]+)?($|[^a-z0-9._-])`)

func (p *protector) checkCommand(command string) error {
	norm := command
	if runtime.GOOS == "windows" {
		norm = strings.ReplaceAll(norm, `\`, "/")
	} else {
		norm = strings.ReplaceAll(norm, `\`, "")
	}
	norm = strings.ToLower(norm)
	if envWord.MatchString(norm) {
		return fmt.Errorf("refused: the command reaches a .env file, %s", protectedWhy)
	}
	for _, w := range p.words {
		if containsPathWord(norm, w.match) {
			return fmt.Errorf("refused: the command reaches %s, %s", w.shown, protectedWhy)
		}
	}
	if m := secretTools.FindStringSubmatch(norm); m != nil {
		return fmt.Errorf("refused: %q reads stored passwords or keys, which Arza can't reach", strings.TrimSpace(m[2]))
	}
	return nil
}

func containsPathWord(s, w string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(w)
		if (start == 0 || !pathChar(s[start-1])) && (end == len(s) || !pathChar(s[end])) {
			return true
		}
		i = start + 1
	}
}

func pathChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return string(filepath.Separator)
	}
	return h
}
