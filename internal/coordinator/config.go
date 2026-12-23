package coordinator

import (
	_ "embed"
	"errors"
	"fmt"
	"io"

	"github.com/BurntSushi/toml"
	"singleflight/internal/local"
)

//go:embed config.example.toml
var Example []byte

type Config struct {
	Limits struct {
		Total  int `toml:"total_sessions"`
		Agents int `toml:"coding_agents"`
		Chats  int `toml:"browser_chats"`
	} `toml:"limits"`
	Behavior struct {
		Detect   bool `toml:"detect_running_agents"`
		Delay    int  `toml:"override_delay_seconds"`
		Override bool `toml:"allow_override"`
		Idle     int  `toml:"idle_timeout_minutes"`
	} `toml:"behavior"`
	Privacy struct {
		Analytics bool `toml:"analytics"`
		Activity  bool `toml:"activity"`
		Prompts   bool `toml:"store_prompts"`
		Titles    bool `toml:"store_conversation_titles"`
	} `toml:"privacy"`
	Applications struct {
		Claude    bool `toml:"claude_code"`
		OpenCode  bool `toml:"opencode"`
		Codex     bool `toml:"codex"`
		ChatGPT   bool `toml:"chatgpt"`
		ClaudeWeb bool `toml:"claude_web"`
		Gemini    bool `toml:"gemini"`
	} `toml:"applications"`
}

func Parse(raw []byte) (Config, error) {
	var c Config
	if _, err := toml.Decode(string(Example), &c); err != nil {
		panic(err)
	}
	if raw != nil {
		meta, err := toml.Decode(string(raw), &c)
		if err != nil {
			return c, errors.New("invalid config.toml, check TOML syntax and value types")
		}
		if keys := meta.Undecoded(); len(keys) > 0 {
			return c, fmt.Errorf("unknown config.toml setting %q", keys[0].String())
		}
	}
	l, b := c.Limits, c.Behavior
	if l.Total < 1 || l.Total > 100 || l.Agents < 1 || l.Agents > 100 || l.Chats < 1 || l.Chats > 100 {
		return c, errors.New("session limits must be between 1 and 100")
	}
	if b.Delay < 0 || b.Delay > 86400 || b.Idle < 1 || b.Idle > 43200 {
		return c, errors.New("set delay to 0–86400 seconds and idle timeout to 1–43200 minutes")
	}
	if c.Privacy.Prompts || c.Privacy.Titles {
		return c, errors.New("singleflight cannot store prompts or conversation titles")
	}
	return c, nil
}

func ReadConfig(d local.Dir) (Config, error) {
	raw, err := d.Read("config.toml", 65536)
	if err != nil {
		return Config{}, err
	}
	return Parse(raw)
}

type App string

const (
	Claude      App = "claude_code"
	OpenCode    App = "opencode"
	Codex       App = "codex"
	ChatGPT     App = "chatgpt"
	ClaudeWeb   App = "claude_web"
	Gemini      App = "gemini"
	MacOpenCode App = "mac_opencode"
	MacChatGPT  App = "mac_chatgpt"
	MacClaude   App = "mac_claude"
)

func (a App) Browser() bool { return a == ChatGPT || a == ClaudeWeb || a == Gemini }
func (a App) Mac() bool     { return a == MacOpenCode || a == MacChatGPT || a == MacClaude }
func (a App) chat() bool    { return a.Browser() || a == MacChatGPT || a == MacClaude }

func (a App) Name() string {
	switch a {
	case Claude:
		return "Claude Code"
	case OpenCode:
		return "OpenCode"
	case Codex:
		return "Codex CLI"
	case ChatGPT:
		return "ChatGPT"
	case ClaudeWeb:
		return "Claude.ai"
	case Gemini:
		return "Gemini"
	case MacOpenCode:
		return "OpenCode for Mac"
	case MacChatGPT:
		return "ChatGPT for Mac"
	case MacClaude:
		return "Claude for Mac"
	}
	return ""
}

func (c Config) Enabled(a App) bool {
	v := c.Applications
	switch a {
	case Claude:
		return v.Claude
	case OpenCode, MacOpenCode:
		return v.OpenCode
	case Codex:
		return v.Codex
	case ChatGPT, MacChatGPT:
		return v.ChatGPT
	case ClaudeWeb, MacClaude:
		return v.ClaudeWeb
	case Gemini:
		return v.Gemini
	}
	return false
}

func (c Config) Write(w io.Writer) error {
	return toml.NewEncoder(w).Encode(c)
}
