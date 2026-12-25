package config_test

import (
	"testing"
	"time"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/config"
)

func clearEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "")
	t.Setenv("OWNER_NAME", "")
	t.Setenv("OWNER_WORK_START", "")
	t.Setenv("OWNER_WORK_END", "")
	t.Setenv("WEB_DIR", "")
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg := config.Load()

	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %q", cfg.Port)
	}
	if cfg.OwnerName != "Calendar Owner" {
		t.Errorf("expected default owner name %q, got %q", "Calendar Owner", cfg.OwnerName)
	}
	hours, err := cfg.WorkingHours()
	if err != nil {
		t.Fatalf("WorkingHours returned error: %v", err)
	}
	if hours.Start != 9*time.Hour || hours.End != 18*time.Hour {
		t.Errorf("expected 09:00-18:00, got %v-%v", hours.Start, hours.End)
	}
	if hours.Duration() != 9*time.Hour {
		t.Errorf("expected 9h working day, got %v", hours.Duration())
	}
	if cfg.WebDir != "" {
		t.Errorf("expected empty WebDir by default, got %q", cfg.WebDir)
	}
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("OWNER_NAME", "Ada")
	t.Setenv("OWNER_WORK_START", "10:30")
	t.Setenv("OWNER_WORK_END", "12:45")
	t.Setenv("WEB_DIR", "/app/web")

	cfg := config.Load()

	if cfg.Port != "9090" || cfg.OwnerName != "Ada" || cfg.WebDir != "/app/web" {
		t.Errorf("unexpected config values: %+v", cfg)
	}
	hours, err := cfg.WorkingHours()
	if err != nil {
		t.Fatalf("WorkingHours returned error: %v", err)
	}
	if hours.Start != 10*time.Hour+30*time.Minute {
		t.Errorf("expected 10:30 start, got %v", hours.Start)
	}
	if hours.End != 12*time.Hour+45*time.Minute {
		t.Errorf("expected 12:45 end, got %v", hours.End)
	}
}

func TestWorkingHoursRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name  string
		start string
		end   string
	}{
		{name: "malformed start", start: "9am", end: "18:00"},
		{name: "malformed end", start: "09:00", end: "18"},
		{name: "equal bounds", start: "09:00", end: "09:00"},
		{name: "end before start", start: "18:00", end: "09:00"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{OwnerWorkStart: tc.start, OwnerWorkEnd: tc.end}
			if _, err := cfg.WorkingHours(); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}
