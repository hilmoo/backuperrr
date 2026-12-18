package app //nolint:testpackage // exercises unexported validation

import (
	"errors"
	"testing"
	"time"
)

func TestValidatePolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   PolicyInput
		want error
	}{
		{"hourly", PolicyInput{Schedule: "15 * * * *", MaxAge: 3 * time.Hour}, nil},
		{"bad cron", PolicyInput{Schedule: "every hour", MaxAge: time.Hour}, ErrInvalidSchedule},
		{"zero max age", PolicyInput{Schedule: "@daily", MaxAge: 0}, ErrInvalidMaxAge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := validatePolicy(tt.in); !errors.Is(err, tt.want) {
				t.Errorf("validatePolicy() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAppNamePattern(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"vaultwarden": true, "my-app-2": true, "Vaultwarden": false, "-x": false, "a/b": false, "": false,
	} {
		if got := appNamePattern.MatchString(name); got != want {
			t.Errorf("appNamePattern(%q) = %v, want %v", name, got, want)
		}
	}
}
