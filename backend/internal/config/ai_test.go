package config

import "testing"

func TestResolveAI(t *testing.T) {
	cases := []struct {
		env      map[string]string
		provider string
		enabled  bool
		model    string
	}{
		{map[string]string{}, "", false, ""},
		{map[string]string{"GEMINI_API_KEY": "g"}, "gemini", true, ""},
		{map[string]string{"OPENAI_API_KEY": "o", "AI_MODEL": "gpt-5-mini"}, "openai", true, "gpt-5-mini"},
		{map[string]string{"AI_BASE_URL": "http://host.docker.internal:11434/v1", "AI_MODEL": "qwen2.5vl"}, "compatible", true, "qwen2.5vl"},
		{map[string]string{"ANTHROPIC_API_KEY": "a"}, "claude", true, "claude-opus-5-5"},
		{map[string]string{"GEMINI_API_KEY": "g", "ANTHROPIC_API_KEY": "a"}, "gemini", true, ""},
		{map[string]string{"GEMINI_API_KEY": "g", "AI_GRADING": "off"}, "gemini", false, ""},
		{map[string]string{"AI_PROVIDER": "openai"}, "openai", false, ""},
	}
	keys := []string{"GEMINI_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "AI_API_KEY", "AI_BASE_URL", "AI_PROVIDER", "AI_MODEL", "AI_GRADING"}
	for i, tc := range cases {
		for _, k := range keys {
			t.Setenv(k, tc.env[k])
		}
		c := &Config{AIModel: env("AI_MODEL", "")}
		c.resolveAI()
		if c.AIProvider != tc.provider || c.AIEnabled != tc.enabled || c.AIModel != tc.model {
			t.Errorf("case %d: got %q enabled=%v model=%q", i, c.AIProvider, c.AIEnabled, c.AIModel)
		}
	}
}

// Without JWT_SECRET, development must not fall back to a secret anyone can
// read in the source code.
func TestDevJWTSecretIsRandom(t *testing.T) {
	t.Setenv("DATABASE_URL", "x")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("APP_ENV", "development")
	a, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Load()
	if len(a.JWTSecret) < 32 || string(a.JWTSecret) == string(b.JWTSecret) ||
		string(a.JWTSecret) == "dev-only-insecure-secret-key-change-me-32b" {
		t.Fatalf("development JWT secret is fixed or short: %q", a.JWTSecret)
	}
}
