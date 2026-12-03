package settings

import (
	"errors"
	"fmt"
	"regexp"
)

// Appearance changes only the human Web projection, never terminal bytes.
type Appearance struct {
	Enabled bool            `toml:"enabled" json:"enabled"`
	Rules   []HighlightRule `toml:"rules" json:"rules"`
}
type HighlightRule struct {
	Name          string `toml:"name" json:"name"`
	Pattern       string `toml:"pattern" json:"pattern"`
	Regex         bool   `toml:"regex" json:"regex"`
	CaseSensitive bool   `toml:"case_sensitive" json:"case_sensitive"`
	Enabled       bool   `toml:"enabled" json:"enabled"`
	Foreground    string `toml:"foreground" json:"foreground"`
	Background    string `toml:"background" json:"background"`
	OverrideANSI  bool   `toml:"override_ansi" json:"override_ansi"`
}

func DefaultAppearance() Appearance {
	rule := func(name, pattern, color string) HighlightRule {
		return HighlightRule{Name: name, Pattern: pattern, Regex: true, Enabled: true, Foreground: color}
	}
	return Appearance{Enabled: true, Rules: []HighlightRule{
		rule("错误", `\b(errors?|failed|failure|fatal|denied|critical)\b`, "#ff8585"),
		rule("警告", `\b(warn|warning)\b`, "#ffd479"),
		rule("链路异常", `\b(?:link|protocol|state|status|is)\s+(?:is\s+)?down\b`, "#ff8585"),
		rule("链路正常", `\b(?:link|protocol|state|status|is)\s+(?:is\s+)?up\b`, "#83e6b0"),
		rule("IPv4", `\b(?:(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])\b`, "#88d8ff"),
		rule("MAC", `\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b|\b[0-9a-f]{4}(?:\.[0-9a-f]{4}){2}\b`, "#c8b0ff"),
		rule("接口", `\b(?:GigabitEthernet|TenGigabitEthernet|FastEthernet|Ethernet|Loopback|Vlan|Port-channel|Gi|Te|Fa|Eth)\d+(?:[/.:-]\d+)*\b`, "#88d8ff"),
	}}
}

var appearanceColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (a Appearance) Validate() error {
	if len(a.Rules) > 32 {
		return errors.New("最多 32 条高亮规则")
	}
	for i, r := range a.Rules {
		if len(r.Name) == 0 || len(r.Name) > 128 || len(r.Pattern) == 0 || len(r.Pattern) > 512 {
			return fmt.Errorf("规则 %d: 名称须为 1..128 字节，匹配表达式须为 1..512 字节", i+1)
		}
		if r.Foreground == "" && r.Background == "" {
			return fmt.Errorf("规则 %d: 至少指定一种颜色", i+1)
		}
		for _, c := range []string{r.Foreground, r.Background} {
			if c != "" && !appearanceColor.MatchString(c) {
				return fmt.Errorf("规则 %d: 颜色须为 #RRGGBB", i+1)
			}
		}
	}
	return nil
}
