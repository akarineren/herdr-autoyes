package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
)

const label = "autoyes" // terminal label: "on" or "off"; absent = config.default_on

type config struct {
	DefaultOn bool     `json:"default_on"`
	Deny      []string `json:"deny"`

	deny []*regexp.Regexp // compiled Deny, same order
}

// Best effort, not a sandbox: these catch the usual destructive or
// irreversible commands. Requests are whitespace-folded before matching and
// matching ignores case. `[^|;&]*` keeps a match inside one command.
var defaultDeny = []string{
	`\b(rm|Remove-Item|ri|del|erase|rd|rmdir)\b[^|;&]*\s--?\w*[rf]`,
	`\b(rmdir|rd)\b[^|;&]*\s/s\b|\b(del|erase)\b[^|;&]*\s/[sfq]\b`,
	`\bfind\b[^|;&]*\s-(delete\b|exec\s+rm\b)`,
	`\bgit\s+push\b[^|;&]*(\s-\w*f|--force|\s\+\S|\s:\S|--delete|\s-d\b|--mirror)`,
	`\bgit\s+(reset\s+--hard|clean\b[^|;&]*\s-\w*f|branch\b[^|;&]*\s-D\b|checkout\s+(--\s|\.(\s|$))|restore\b|stash\s+(clear|drop)|filter-(branch|repo)|update-ref\s+-d)`,
	`\b(drop|truncate)\s+(table|database|schema)\b|\bdelete\s+from\b`,
	`\b(terraform\s+(apply|destroy)|kubectl\s+(delete|apply)|helm\s+(install|upgrade|uninstall|delete))\b`,
	`\b(npm|pnpm|yarn|cargo|gem|twine)\s+publish\b|\bdeploy\b`,
	`\b(sudo|doas|su|runas)\b|-Verb\s+RunAs\b|\b(shutdown|reboot|halt|poweroff|diskpart|mkfs\S*)\b|\bdd\s+if=|\bformat\s+[a-z]:`,
	`\b(chmod|chown)\b[^|;&]*\s-\w*R|\bchmod\b[^|;&]*\b777\b`,
	`\.env\b|\.ssh[/\\]|\bid_(rsa|ed25519|ecdsa)\b|credential|secret|\bpassword\b|\btoken\b`,
	`\b(curl|wget|iwr|irm|Invoke-WebRequest|Invoke-RestMethod)\b[^;&]*\|\s*(sudo\s+)?(\w*sh|python\d*|node|perl|ruby|iex|Invoke-Expression)\b|[$<]\(\s*(curl|wget)\b`,
}

// parseConfig compiles every deny rule; one bad rule fails the whole file, so
// a typo can never silently drop a rule.
func parseConfig(b []byte) (config, error) {
	var cfg config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	for _, r := range cfg.Deny {
		re, err := regexp.Compile("(?i)" + r)
		if err != nil {
			return cfg, fmt.Errorf("deny rule %q: %w", r, err)
		}
		cfg.deny = append(cfg.deny, re)
	}
	return cfg, nil
}

// readConfig writes the defaults on first run. Any other failure is an error:
// the caller approves nothing until the file is fixed.
func readConfig(path string) (config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		b, _ = json.MarshalIndent(config{Deny: defaultDeny}, "", "  ")
		b = append(b, '\n')
		err = os.WriteFile(path, b, 0o644)
	}
	if err != nil {
		return config{}, err
	}
	return parseConfig(b)
}

func enabled(cfg config, labels map[string]string) bool {
	switch labels[label] {
	case "on":
		return true
	case "off":
		return false
	}
	return cfg.DefaultOn
}

// deniedBy returns the first rule matching any of the texts, or "".
func deniedBy(cfg config, texts ...string) string {
	for i, re := range cfg.deny {
		for _, t := range texts {
			if re.MatchString(fold(t)) {
				return cfg.Deny[i]
			}
		}
	}
	return ""
}
