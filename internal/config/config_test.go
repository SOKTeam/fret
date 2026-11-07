package config

import (
	"log/slog"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil, envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.CollecteAddr != "127.0.0.1:9666" || cfg.Auth != AuthPassword || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("valeurs par défaut inattendues : %+v", cfg)
	}
}

func TestLoadPrecedence(t *testing.T) {
	env := envMap(map[string]string{"FRET_ADDR": ":9000", "FRET_AUTH": "none", "FRET_LOG_LEVEL": "debug"})
	cfg, err := Load([]string{"-addr", ":7000"}, env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":7000" {
		t.Errorf("le flag doit l'emporter : %s", cfg.Addr)
	}
	if cfg.Auth != AuthNone {
		t.Errorf("FRET_AUTH ignoré : %s", cfg.Auth)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("FRET_LOG_LEVEL ignoré : %s", cfg.LogLevel)
	}
}

func TestLoadInvalid(t *testing.T) {
	cases := map[string]map[string]string{
		"auth":       {"FRET_AUTH": "ldap"},
		"log-level":  {"FRET_LOG_LEVEL": "bavard"},
		"log-format": {"FRET_LOG_FORMAT": "xml"},
	}
	for name, env := range cases {
		if _, err := Load(nil, envMap(env)); err == nil {
			t.Errorf("%s : une erreur était attendue", name)
		}
	}
}
