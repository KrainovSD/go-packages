package helpers

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSafeWork(t *testing.T) {
	t.Run("no panic", func(t *testing.T) {
		var err = SafeWork(func() error { return nil })
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	t.Run("returned error", func(t *testing.T) {
		var err = SafeWork(func() error { return errors.New("boom") })
		if err == nil || err.Error() != "boom" {
			t.Errorf("expected boom, got %v", err)
		}
	})
	t.Run("recover", func(t *testing.T) {
		var err = SafeWork(func() error {
			var slice []string = make([]string, 0, 5)
			var _ = slice[2]
			return nil
		})
		if err == nil {
			t.Errorf("expected error")
		}
	})
	t.Run("panic with error", func(t *testing.T) {
		var expected = errors.New("panic error")
		var err = SafeWork(func() error { panic(expected) })
		if !errors.Is(err, expected) {
			t.Errorf("expected wrapped panic error, got %v", err)
		}
	})
}

func TestToPtrNonEmpty(t *testing.T) {
	t.Run("nil for zero value", func(t *testing.T) {
		var cases = []struct {
			name string
			got  bool
		}{
			{name: "string", got: ToPtrNonEmpty("") == nil},
			{name: "int", got: ToPtrNonEmpty(0) == nil},
			{name: "bool", got: ToPtrNonEmpty(false) == nil},
		}
		for _, testCase := range cases {
			if !testCase.got {
				t.Errorf("%s: expected nil for zero value", testCase.name)
			}
		}
	})
	t.Run("pointer for non-empty value", func(t *testing.T) {
		var strPtr = ToPtrNonEmpty("hello")
		if strPtr == nil || *strPtr != "hello" {
			t.Errorf("expected pointer to \"hello\", got %v", strPtr)
		}
		var intPtr = ToPtrNonEmpty(42)
		if intPtr == nil || *intPtr != 42 {
			t.Errorf("expected pointer to 42, got %v", intPtr)
		}
		var boolPtr = ToPtrNonEmpty(true)
		if boolPtr == nil || *boolPtr != true {
			t.Errorf("expected pointer to true, got %v", boolPtr)
		}
	})
	t.Run("independent pointers", func(t *testing.T) {
		var first = ToPtrNonEmpty("a")
		var second = ToPtrNonEmpty("a")
		if first == second {
			t.Error("expected distinct pointers for equal values")
		}
		*first = "b"
		if *second != "a" {
			t.Errorf("expected second value unaffected, got %q", *second)
		}
	})
}

func TestRandomHex(t *testing.T) {
	t.Run("length", func(t *testing.T) {
		var value, err = RandomHex(32)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(value) != 32 {
			t.Errorf("expected 32 chars, got %d", len(value))
		}
		if !regexp.MustCompile(`^[0-9a-f]+$`).MatchString(value) {
			t.Errorf("expected hex chars, got %q", value)
		}
	})
	t.Run("odd length rounds up", func(t *testing.T) {
		var value, err = RandomHex(5)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(value) != 6 {
			t.Errorf("expected 6 chars for odd length (byte count rounds up), got %d", len(value))
		}
	})
	t.Run("unique", func(t *testing.T) {
		var seen = make(map[string]struct{}, 100)
		for range 100 {
			var value, err = RandomHex(16)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, ok := seen[value]; ok {
				t.Fatalf("duplicated random value: %q", value)
			}
			seen[value] = struct{}{}
		}
	})
}

func TestRandomBase64(t *testing.T) {
	var value, err = RandomBase64(32)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.ContainsAny(value, "+/") {
		t.Errorf("expected url-safe base64, got %q", value)
	}
	var value2, _ = RandomBase64(32)
	if value == value2 {
		t.Error("expected unique values")
	}
}

func TestURLJoin(t *testing.T) {
	var cases = []struct {
		elems    []string
		expected string
	}{
		{elems: []string{"http://host", "api", "v1"}, expected: "http://host/api/v1"},
		{elems: []string{"http://host/", "/api/", "/v1/"}, expected: "http://host/api/v1"},
		{elems: []string{"a"}, expected: "a"},
		{elems: []string{"", "b"}, expected: "b"},
		{elems: []string{}, expected: ""},
		{elems: []string{"", ""}, expected: ""},
	}
	for _, testCase := range cases {
		var got = URLJoin(testCase.elems...)
		if got != testCase.expected {
			t.Errorf("URLJoin(%v): expected %q, got %q", testCase.elems, testCase.expected, got)
		}
	}
}

func TestBase64ToString(t *testing.T) {
	var value, err = Base64ToString("aGVsbG8=")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "hello" {
		t.Errorf("expected hello, got %q", value)
	}
	if _, err = Base64ToString("!!!"); err == nil {
		t.Error("expected error on invalid base64")
	}
}

func TestRandomFileName(t *testing.T) {
	var name, err = RandomFileName("photo.jpeg", 16)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !regexp.MustCompile(`^file_\d+_[0-9a-f]{16}\.jpeg$`).MatchString(name) {
		t.Errorf("unexpected file name: %q", name)
	}
	var noExt, noExtErr = RandomFileName("noext", 0)
	if noExtErr != nil {
		t.Fatalf("unexpected error: %v", noExtErr)
	}
	if strings.Contains(noExt, ".") {
		t.Errorf("expected no extension, got %q", noExt)
	}

	var dotOnly, dotErr = RandomFileName("dot.", 0)
	if dotErr != nil {
		t.Fatalf("unexpected error: %v", dotErr)
	}
	if strings.HasSuffix(dotOnly, ".") {
		t.Errorf("expected trailing dot dropped, got %q", dotOnly)
	}
}

func TestTruncateString(t *testing.T) {
	t.Run("shorter than limit", func(t *testing.T) {
		if got := TruncateString("abc", 10); got != "abc" {
			t.Errorf("expected abc, got %q", got)
		}
	})
	t.Run("exact length", func(t *testing.T) {
		if got := TruncateString("abc", 3); got != "abc" {
			t.Errorf("expected abc, got %q", got)
		}
	})
	t.Run("truncate", func(t *testing.T) {
		if got := TruncateString("abcdef", 3); got != "abc" {
			t.Errorf("expected abc, got %q", got)
		}
	})
	t.Run("multibyte runes", func(t *testing.T) {
		if got := TruncateString("привет", 3); got != "при" {
			t.Errorf("expected при, got %q", got)
		}
	})
	t.Run("empty", func(t *testing.T) {
		if got := TruncateString("", 5); got != "" {
			t.Errorf("expected empty, got %q", got)
		}
	})
}

func TestLimitWork(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var result string
		var err = LimitWork(context.Background(), time.Second, func(ctx context.Context) error {
			result = "done"
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result != "done" {
			t.Errorf("expected fn executed, got %q", result)
		}
	})
	t.Run("fn error", func(t *testing.T) {
		var err = LimitWork(context.Background(), time.Second, func(ctx context.Context) error {
			return errors.New("boom")
		})
		if err == nil || err.Error() != "boom" {
			t.Errorf("expected boom, got %v", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		var err = LimitWork(context.Background(), 20*time.Millisecond, func(ctx context.Context) error {
			time.Sleep(300 * time.Millisecond)
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("expected DeadlineExceeded, got %v", err)
		}
	})
	t.Run("no limit", func(t *testing.T) {
		var err = LimitWork(context.Background(), 0, func(ctx context.Context) error {
			return nil
		})
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	t.Run("ctx canceled", func(t *testing.T) {
		var ctx, cancel = context.WithCancel(context.Background())
		cancel()
		var release = make(chan struct{})
		t.Cleanup(func() { close(release) })
		var err = LimitWork(ctx, 0, func(ctx context.Context) error {
			<-release
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected Canceled, got %v", err)
		}
	})
}
