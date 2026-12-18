package agent //nolint:testpackage // exercises unexported validation

import (
	"errors"
	"testing"
	"time"
)

func noRetention() Retention {
	return Retention{KeepWithin: nil, KeepDaily: nil, KeepWeekly: nil, KeepMonthly: nil}
}

func policy(schedule string, maxAge time.Duration, r Retention) PolicyInput {
	return PolicyInput{Schedule: schedule, MaxAge: maxAge, Enabled: true, Retention: r}
}

func TestValidatePolicy(t *testing.T) {
	t.Parallel()

	negativeDaily := noRetention()
	negativeDaily.KeepDaily = new(int64(-1))
	negativeWithin := noRetention()
	negativeWithin.KeepWithin = new(-time.Hour)

	tests := []struct {
		name string
		in   PolicyInput
		want error
	}{
		{"hourly", policy("15 * * * *", 3*time.Hour, noRetention()), nil},
		{"bad cron", policy("every hour", time.Hour, noRetention()), ErrInvalidSchedule},
		{"zero max age", policy("@daily", 0, noRetention()), ErrInvalidMaxAge},
		{"negative daily", policy("@daily", time.Hour, negativeDaily), ErrInvalidRetention},
		{"negative within", policy("@daily", time.Hour, negativeWithin), ErrInvalidRetention},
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

func TestNamePattern(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"vaultwarden": true, "my-app-2": true, "ab": true,
		"a": false, "Vaultwarden": false, "-x": false, "a/b": false, "": false,
	} {
		if got := namePattern.MatchString(name); got != want {
			t.Errorf("namePattern(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestStatusAfterEnable(t *testing.T) {
	t.Parallel()

	key := new("age1x")
	if got := statusAfterEnable(nil, 0); got != StatusPending {
		t.Errorf("no key: %s", got)
	}
	if got := statusAfterEnable(key, 0); got != StatusEnrolled {
		t.Errorf("key, no credentials: %s", got)
	}
	if got := statusAfterEnable(key, 1); got != StatusReady {
		t.Errorf("provisioned: %s", got)
	}
}
