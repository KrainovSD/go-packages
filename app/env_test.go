package app

import (
	"log/slog"
	"testing"
)

func TestNewEnvSystemConfig(t *testing.T) {
	t.Run("parsed", func(t *testing.T) {
		t.Setenv("APP_PORT", "8080")
		t.Setenv("APP_LOG_LEVEL", "debug")
		t.Setenv("APP_LOG_COLOR", "true")
		t.Setenv("APP_COMPRESS_RESPONSE", "true")
		t.Setenv("APP_COMPRESS_RESPONSE_LEVEL", "9")
		t.Setenv("APP_COMPRESS_RESPONSE_MIN_SIZE", "1024")
		t.Setenv("APP_OTLP_EXPORTER_URL", "localhost:4317")
		t.Setenv("APP_OTLP_PROTOCOL", "http")
		t.Setenv("APP_PPROF", "true")
		t.Setenv("APP_PPROF_PORT", "9090")

		var config = NewEnvSystemConfig("APP_")
		if config.Port != 8080 {
			t.Errorf("expected port 8080, got %d", config.Port)
		}
		if config.LogLevel != slog.LevelDebug {
			t.Errorf("expected debug level, got %v", config.LogLevel)
		}
		if !config.LogColor {
			t.Error("expected LogColor true")
		}
		if !config.CompressResponse {
			t.Error("expected CompressResponse true")
		}
		if config.CompressResponseLevel != 9 {
			t.Errorf("expected compress level 9, got %d", config.CompressResponseLevel)
		}
		if config.CompressResponseMinSize != 1024 {
			t.Errorf("expected compress min size 1024, got %d", config.CompressResponseMinSize)
		}
		if config.OtlpExporterURL != "localhost:4317" {
			t.Errorf("unexpected otlp url: %q", config.OtlpExporterURL)
		}
		if config.OtlpExporterProtocol != "http" {
			t.Errorf("unexpected otlp protocol: %q", config.OtlpExporterProtocol)
		}
		if !config.Pprof {
			t.Error("expected Pprof true")
		}
		if config.PprofPort != 9090 {
			t.Errorf("expected pprof port 9090, got %d", config.PprofPort)
		}
	})
	t.Run("log levels", func(t *testing.T) {
		var cases = map[string]slog.Level{
			"debug": slog.LevelDebug,
			"info":  slog.LevelInfo,
			"warn":  slog.LevelWarn,
			"error": slog.LevelError,
			"DEBUG": slog.LevelDebug,
			"Warn":  slog.LevelWarn,
			"bogus": slog.LevelInfo,
		}
		for value, expected := range cases {
			t.Setenv("APP_LOG_LEVEL", value)
			var config = NewEnvSystemConfig("APP_")
			if config.LogLevel != expected {
				t.Errorf("level %q: expected %v, got %v", value, expected, config.LogLevel)
			}
		}
	})
	t.Run("invalid ints ignored", func(t *testing.T) {
		t.Setenv("APP_PORT", "not-a-number")
		t.Setenv("APP_PPROF_PORT", "not-a-number")
		var config = NewEnvSystemConfig("APP_")
		if config.Port != 3000 {
			t.Errorf("expected default port, got %d", config.Port)
		}
		if config.PprofPort != 9000 {
			t.Errorf("expected default pprof port, got %d", config.PprofPort)
		}
	})
}

func TestNewEnvPrefix(t *testing.T) {
	t.Setenv("SVC_POSTGRES_CONNECTION", "postgres://localhost/db")
	t.Setenv("APP_POSTGRES_CONNECTION", "postgres://other/db")
	var config = NewEnvPostgresConfig("SVC_")
	if config.Connection != "postgres://localhost/db" {
		t.Errorf("expected prefixed env used, got %q", config.Connection)
	}
}
