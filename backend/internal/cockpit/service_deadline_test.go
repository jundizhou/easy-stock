package cockpit

import (
	"testing"
	"time"
)

func TestPatrolDeadlineExceedsModelResponseBudget(t *testing.T) {
	service := NewService(nil, Feed{}, nil, nil, nil)
	if service.timeout <= 10*time.Minute {
		t.Fatalf("patrol timeout %s leaves no room above the 10-minute model response budget", service.timeout)
	}
}

func TestPatrolTimeoutFollowsModelResponseBudget(t *testing.T) {
	cases := []struct {
		name       string
		configured time.Duration
		seconds    int
		want       time.Duration
	}{
		{"fallback without settings", 12 * time.Minute, 0, 12 * time.Minute},
		{"600 second model", 12 * time.Minute, 600, 12 * time.Minute},
		{"900 second model", 12 * time.Minute, 900, 17 * time.Minute},
		{"short model keeps floor", 12 * time.Minute, 60, 6 * time.Minute},
		{"longest allowed model", 12 * time.Minute, 3600, 62 * time.Minute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := patrolTimeout(tc.configured, tc.seconds); got != tc.want {
				t.Fatalf("patrolTimeout(%s, %d) = %s, want %s", tc.configured, tc.seconds, got, tc.want)
			}
		})
	}
}
