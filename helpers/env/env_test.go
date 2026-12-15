package env

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Run("basic", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=bar"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("trims key and value", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "  FOO  =  bar  "))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("empty value", func(t *testing.T) {
		trackEnv(t, "EMPTY")
		loadEnv(t, writeEnvFile(t, "EMPTY="))
		assertEnv(t, "EMPTY", "")
	})
	t.Run("single char key with empty value", func(t *testing.T) {
		trackEnv(t, "X")
		loadEnv(t, writeEnvFile(t, "X=\n"))
		assertEnv(t, "X", "")
	})
	t.Run("comment lines skipped", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "# comment\n   # indented comment\nFOO=bar\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("inline comment stripped", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=bar # baz # other\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("hash without space kept", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=bar#baz\n"))
		assertEnv(t, "FOO", "bar#baz")
	})
	t.Run("escaped hash kept", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, `FOO=a\#b`+"\n"))
		assertEnv(t, "FOO", `a\#b`)
	})
	t.Run("single quotes literal", func(t *testing.T) {
		trackEnv(t, "FOO", "BAR")
		loadEnv(t, writeEnvFile(t, "FOO='a b'\nBAR='a\\nb'\n"))
		assertEnv(t, "FOO", "a b")
		assertEnv(t, "BAR", `a\nb`)
	})
	t.Run("single quote escape not supported", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO='a\\'b'\n"))
		assertEnv(t, "FOO", `a\`)
	})
	t.Run("double quotes", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=\"a b\"\n"))
		assertEnv(t, "FOO", "a b")
	})
	t.Run("double quotes unescape", func(t *testing.T) {
		trackEnv(t, "NEWLINE", "TAB", "QUOTE", "BACKSLASH")
		loadEnv(t, writeEnvFile(t, "NEWLINE=\"a\\nb\"\nTAB=\"a\\tb\"\nQUOTE=\"a\\\"b\"\nBACKSLASH=\"a\\\\b\"\n"))
		assertEnv(t, "NEWLINE", "a\nb")
		assertEnv(t, "TAB", "a\tb")
		assertEnv(t, "QUOTE", `a"b`)
		assertEnv(t, "BACKSLASH", `a\b`)
	})
	t.Run("quoted value with trailing comment", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=\"bar\" # comment\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("export prefix", func(t *testing.T) {
		trackEnv(t, "FOO", "BAR", "BAZ")
		loadEnv(t, writeEnvFile(t, "export FOO=1\nexport   BAR=2\nexport\tBAZ=3\n"))
		assertEnv(t, "FOO", "1")
		assertEnv(t, "BAR", "2")
		assertEnv(t, "BAZ", "3")
	})
	t.Run("export word not stripped", func(t *testing.T) {
		trackEnv(t, "exported")
		loadEnv(t, writeEnvFile(t, "exported=1\n"))
		assertEnv(t, "exported", "1")
	})
	t.Run("does not override existing", func(t *testing.T) {
		t.Setenv("FOO", "existing")
		loadEnv(t, writeEnvFile(t, "FOO=new\n"))
		assertEnv(t, "FOO", "existing")
	})
	t.Run("lines without equal skipped", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "just-text\n\n   \nFOO=bar\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("empty key skipped", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "=value\nFOO=bar\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("value with equals", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=a=b=c\n"))
		assertEnv(t, "FOO", "a=b=c")
	})
	t.Run("crlf line endings", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=bar\r\nBAZ=qux\r\n"))
		assertEnv(t, "FOO", "bar")
	})
	t.Run("unicode value", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=привет мир\n"))
		assertEnv(t, "FOO", "привет мир")
	})
	t.Run("multiple keys", func(t *testing.T) {
		trackEnv(t, "A", "B")
		loadEnv(t, writeEnvFile(t, "A=1\nB=2\n"))
		assertEnv(t, "A", "1")
		assertEnv(t, "B", "2")
	})
	t.Run("missing file is no-op", func(t *testing.T) {
		var path = filepath.Join(t.TempDir(), "does-not-exist")
		if err := Load(path); err != nil {
			t.Fatalf("expected nil for missing file, got %v", err)
		}
	})
	t.Run("unreadable file returns error", func(t *testing.T) {
		if err := Load(t.TempDir()); err == nil {
			t.Fatal("expected error for unreadable file")
		}
	})
	t.Run("unterminated quote kept raw", func(t *testing.T) {
		trackEnv(t, "FOO")
		loadEnv(t, writeEnvFile(t, "FOO=\"bar\n"))
		assertEnv(t, "FOO", "\"bar")
	})
}

func TestParseSlice(t *testing.T) {
	t.Run("missing env", func(t *testing.T) {
		var slice = ParseSlice("MISSING")
		if len(slice) != 0 {
			t.Errorf("expected empty, got %v", slice)
		}
	})
	t.Run("empty", func(t *testing.T) {
		t.Setenv("SLICE", "")
		var slice = ParseSlice("SLICE")
		if len(slice) != 0 {
			t.Errorf("expected empty, got %v", slice)
		}
	})
	t.Run("single", func(t *testing.T) {
		t.Setenv("SLICE", "a")
		var slice = ParseSlice("SLICE")
		if len(slice) != 1 || slice[0] != "a" {
			t.Errorf("unexpected slice: %v", slice)
		}
	})
	t.Run("multiple with spaces", func(t *testing.T) {
		t.Setenv("SLICE", " a , b ,c ")
		var slice = ParseSlice("SLICE")
		if len(slice) != 3 || slice[0] != "a" || slice[1] != "b" || slice[2] != "c" {
			t.Errorf("unexpected slice: %v", slice)
		}
	})
	t.Run("empty and whitespace elements dropped", func(t *testing.T) {
		t.Setenv("SLICE", "a,,  , b ,,c,")
		var slice = ParseSlice("SLICE")
		if len(slice) != 3 || slice[0] != "a" || slice[1] != "b" || slice[2] != "c" {
			t.Errorf("unexpected slice: %v", slice)
		}
	})
	t.Run("trailing comma", func(t *testing.T) {
		t.Setenv("SLICE", "a,b,")
		var slice = ParseSlice("SLICE")
		if len(slice) != 2 || slice[0] != "a" || slice[1] != "b" {
			t.Errorf("unexpected slice: %v", slice)
		}
	})
}

func TestParseInt(t *testing.T) {
	t.Setenv("INT", "42")
	if value := ParseInt("INT"); value == nil || *value != 42 {
		t.Errorf("expected 42, got %v", value)
	}
	t.Setenv("INT", "-7")
	if value := ParseInt("INT"); value == nil || *value != -7 {
		t.Errorf("expected -7, got %v", value)
	}
	t.Setenv("INT", "not-a-number")
	if value := ParseInt("INT"); value != nil {
		t.Errorf("expected nil, got %v", *value)
	}
	t.Setenv("INT", "")
	if value := ParseInt("INT"); value != nil {
		t.Errorf("expected nil on empty, got %v", *value)
	}
}

func TestParseDouble(t *testing.T) {
	t.Setenv("DOUBLE", "3.14")
	if value := ParseDouble("DOUBLE"); value == nil || *value != 3.14 {
		t.Errorf("expected 3.14, got %v", value)
	}
	t.Setenv("DOUBLE", "-2.5e3")
	if value := ParseDouble("DOUBLE"); value == nil || *value != -2500 {
		t.Errorf("expected -2500, got %v", value)
	}
	t.Setenv("DOUBLE", "not-a-number")
	if value := ParseDouble("DOUBLE"); value != nil {
		t.Errorf("expected nil, got %v", *value)
	}
}

func TestParseBool(t *testing.T) {
	var cases = map[string]bool{
		"true":  true,
		"TRUE":  true,
		"1":     true,
		"t":     true,
		"false": false,
		"FALSE": false,
		"0":     false,
		"f":     false,
	}
	for raw, expected := range cases {
		t.Setenv("BOOL", raw)
		var value = ParseBool("BOOL")
		if value == nil || *value != expected {
			t.Errorf("%q: expected %v, got %v", raw, expected, value)
		}
	}
	t.Setenv("BOOL", "not-a-bool")
	if value := ParseBool("BOOL"); value != nil {
		t.Errorf("expected nil, got %v", *value)
	}
	t.Setenv("BOOL", "")
	if value := ParseBool("BOOL"); value != nil {
		t.Errorf("expected nil on empty, got %v", *value)
	}
}

func TestParseDuration(t *testing.T) {
	t.Setenv("DURATION", "5s")
	if value := ParseDuration("DURATION"); value == nil || *value != 5*time.Second {
		t.Errorf("expected 5s, got %v", value)
	}
	t.Setenv("DURATION", "1m30s")
	if value := ParseDuration("DURATION"); value == nil || *value != 90*time.Second {
		t.Errorf("expected 90s, got %v", value)
	}
	t.Setenv("DURATION", "not-a-duration")
	if value := ParseDuration("DURATION"); value != nil {
		t.Errorf("expected nil, got %v", *value)
	}
}

func BenchmarkLoad(b *testing.B) {
	var path = filepath.Join(b.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("FOO=bar\nBAR=baz # comment\nBAZ=\"quoted value\"\nQUX='single'\nexport EXPORTED=1\n"), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = Load(path)
	}
}

func loadEnv(t *testing.T, path string) {
	t.Helper()
	if err := Load(path); err != nil {
		t.Fatalf("load env file: %v", err)
	}
}

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()
	var path = filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	return path
}

func trackEnv(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		_ = os.Unsetenv(name)
	}
	t.Cleanup(func() {
		for _, name := range names {
			_ = os.Unsetenv(name)
		}
	})
}

func assertEnv(t *testing.T, name, expected string) {
	t.Helper()
	var got, ok = os.LookupEnv(name)
	if !ok {
		t.Errorf("expected %s to be set", name)
		return
	}
	if got != expected {
		t.Errorf("%s: expected %q, got %q", name, expected, got)
	}
}
