package identity

import (
	"testing"
	"time"
)

func fakeClock(start time.Time) (func() time.Time, *time.Time) {
	now := start
	return func() time.Time { return now }, &now
}

func TestLimiter_BlocksAfterMaxFailuresUntilTheWindowPasses(t *testing.T) {
	clock, now := fakeClock(time.Unix(0, 0))
	l := NewLimiter(3, time.Minute, clock)
	for i := 0; i < 3; i++ {
		l.RecordFailure("ip:a", "user:x")
	}
	retry, blocked := l.Blocked("ip:a", "user:x")
	if !blocked || retry <= 0 || retry > time.Minute {
		t.Fatalf("Blocked = %v, %v; want blocked with a retry time within the window", retry, blocked)
	}
	*now = now.Add(time.Minute)
	if _, blocked := l.Blocked("ip:a", "user:x"); blocked {
		t.Fatal("still blocked after the window passed")
	}
}

func TestLimiter_EitherKeyBlocks(t *testing.T) {
	clock, _ := fakeClock(time.Unix(0, 0))
	l := NewLimiter(2, time.Minute, clock)
	l.RecordFailure("ip:a", "user:x")
	l.RecordFailure("ip:a", "user:x")
	if _, blocked := l.Blocked("ip:b", "user:x"); !blocked {
		t.Fatal("a full login bucket must block from any address")
	}
	if _, blocked := l.Blocked("ip:a", "user:y"); !blocked {
		t.Fatal("a full address bucket must block for any login")
	}
	if _, blocked := l.Blocked("ip:b", "user:y"); blocked {
		t.Fatal("unrelated keys must not block")
	}
}

func TestLimiter_ClearForgetsOnlyTheNamedKey(t *testing.T) {
	clock, _ := fakeClock(time.Unix(0, 0))
	l := NewLimiter(2, time.Minute, clock)
	l.RecordFailure("user:x")
	l.RecordFailure("user:x")
	l.Clear("user:x")
	if _, blocked := l.Blocked("user:x"); blocked {
		t.Fatal("a cleared login is still blocked")
	}
	l.RecordFailure("ip:a")
	l.RecordFailure("ip:a")
	l.Clear("user:x")
	if _, blocked := l.Blocked("ip:a"); !blocked {
		t.Fatal("clearing one key forgot another")
	}
}
