package app

import (
	"log/slog"
	"strings"

	"github.com/KrainovSD/go-packages/helpers"
	"github.com/KrainovSD/go-packages/helpers/env"
	"github.com/KrainovSD/go-packages/queue"
)

type EnvConfig struct {
	Kafka      *EnvKafkaConfig
	Redis      *EnvRedisConfig
	Postgres   *EnvPostgresConfig
	ClickHouse *EnvClickHouseConfig
	Minio      *EnvMinioConfig
	System     *EnvSystemConfig
}

type EnvKafkaConfig struct {
	Servers         []string
	SecurityOptions queue.KafkaSecurityOptions
}

type EnvPulsarConfig struct {
	URL             string
	SecurityOptions queue.PulsarSecurityOptions
}

type EnvRedisConfig struct {
	Addresses []string
	Username  string
	Password  string
	Mode      string
	DB        int
	Master    string
}

type EnvPostgresConfig struct {
	Connection string
}

type EnvClickHouseConfig struct {
	Connection string
}

type EnvMinioConfig struct {
	Address   string
	AccessKey string
	SecretKey string
	Secure    bool
	Location  string
}

type EnvSystemConfig struct {
	Port                    int
	LogLevel                slog.Level
	LogColor                bool
	CompressResponse        bool
	CompressResponseLevel   int
	CompressResponseMinSize int
	OtlpExporterURL         string
	OtlpExporterProtocol    string
	Pprof                   bool
	PprofPort               int
}

func NewEnvConfig(prefix string) *EnvConfig {
	var config = &EnvConfig{
		Kafka:      NewEnvKafkaConfig(prefix),
		Redis:      NewEnvRedisConfig(prefix),
		Postgres:   NewEnvPostgresConfig(prefix),
		ClickHouse: NewEnvClickHouseConfig(prefix),
		Minio:      NewEnvMinioConfig(prefix),
		System:     NewEnvSystemConfig(prefix),
	}
	return config
}

func NewEnvPulsarConfig(prefix string) *EnvPulsarConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvPulsarConfig{
		URL: env.ParseString(prefixer("PULSAR_URL")),
		SecurityOptions: queue.PulsarSecurityOptions{
			Token:               env.ParseString(prefixer("PULSAR_TOKEN")),
			TokenFile:           env.ParseString(prefixer("PULSAR_TOKEN_FILE")),
			User:                env.ParseString(prefixer("PULSAR_USER")),
			Password:            env.ParseString(prefixer("PULSAR_PASSWORD")),
			TLSLocation:         env.ParseString(prefixer("PULSAR_TLS_LOCATION")),
			TLSKeyLocation:      env.ParseString(prefixer("PULSAR_TLS_KEY_LOCATION")),
			TLSCaLocation:       env.ParseString(prefixer("PULSAR_TLS_CA_LOCATION")),
			TLSAllowInsecure:    helpers.FromPtr(env.ParseBool(prefixer("PULSAR_TLS_ALLOW_INSECURE"))),
			TLSValidateHostname: helpers.FromPtr(env.ParseBool(prefixer("PULSAR_TLS_VALIDATE_HOSTNAME"))),
		},
	}
	return config
}

func NewEnvKafkaConfig(prefix string) *EnvKafkaConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvKafkaConfig{
		Servers: env.ParseSlice(prefixer("KAFKA_SERVERS")),
		SecurityOptions: queue.KafkaSecurityOptions{
			SecurityProtocol: env.ParseString(prefixer("KAFKA_SECURITY_PROTOCOL")),
			TLSCaLocation:    env.ParseString(prefixer("KAFKA_TLS_CA_LOCATION")),
			TLSLocation:      env.ParseString(prefixer("KAFKA_TLS_LOCATION")),
			TLSKeyLocation:   env.ParseString(prefixer("KAFKA_TLS_KEY_LOCATION")),
			SASLMechanism:    env.ParseString(prefixer("KAFKA_SASL_MECHANISM")),
			SASLKeytabPath:   env.ParseString(prefixer("KAFKA_SASL_KEYTAB_PATH")),
			SASLPrincipal:    env.ParseString(prefixer("KAFKA_SASL_PRINCIPAL")),
			User:             env.ParseString(prefixer("KAFKA_USER")),
			Password:         env.ParseString(prefixer("KAFKA_PASSWORD")),
		},
	}
	return config
}

func NewEnvRedisConfig(prefix string) *EnvRedisConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvRedisConfig{
		Addresses: env.ParseSlice(prefixer("REDIS_ADDRESSES")),
		Username:  env.ParseString(prefixer("REDIS_USERNAME")),
		Password:  env.ParseString(prefixer("REDIS_PASSWORD")),
		Mode:      env.ParseString(prefixer("REDIS_MODE")),
		DB:        helpers.FromPtr(env.ParseInt(prefixer("REDIS_DB"))),
		Master:    env.ParseString(prefixer("REDIS_MASTER")),
	}
	return config
}

func NewEnvPostgresConfig(prefix string) *EnvPostgresConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvPostgresConfig{
		Connection: env.ParseString(prefixer("POSTGRES_CONNECTION")),
	}
	return config
}

func NewEnvClickHouseConfig(prefix string) *EnvClickHouseConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvClickHouseConfig{
		Connection: env.ParseString(prefixer("CLICKHOUSE_CONNECTION")),
	}
	return config
}

func NewEnvMinioConfig(prefix string) *EnvMinioConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvMinioConfig{
		Address:   env.ParseString(prefixer("MINIO_ADDRESS")),
		AccessKey: env.ParseString(prefixer("MINIO_ACCESS_KEY")),
		SecretKey: env.ParseString(prefixer("MINIO_SECRET_KEY")),
		Location:  env.ParseString(prefixer("MINIO_LOCATION")),
		Secure:    helpers.FromPtr(env.ParseBool(prefixer("MINIO_SECURE"))),
	}

	return config
}

func NewEnvSystemConfig(prefix string) *EnvSystemConfig {
	var prefixer = env.NewPrefixer(prefix)
	var config = &EnvSystemConfig{}
	config.Port = helpers.WithDefaultPtr(env.ParseInt(prefixer("PORT")), 3000)
	var logLevel = strings.ToLower(env.ParseString(prefixer("LOG_LEVEL")))
	switch logLevel {
	case "debug":
		config.LogLevel = slog.LevelDebug
	case "info":
		config.LogLevel = slog.LevelInfo
	case "warn":
		config.LogLevel = slog.LevelWarn
	case "error":
		config.LogLevel = slog.LevelError
	default:
		config.LogLevel = slog.LevelInfo

	}
	config.LogColor = helpers.FromPtr(env.ParseBool(prefixer("LOG_COLOR")))
	config.CompressResponse = helpers.FromPtr(env.ParseBool(prefixer("COMPRESS_RESPONSE")))
	config.CompressResponseLevel = helpers.FromPtr(env.ParseInt(prefixer("COMPRESS_RESPONSE_LEVEL")))
	config.CompressResponseMinSize = helpers.FromPtr(env.ParseInt(prefixer("COMPRESS_RESPONSE_MIN_SIZE")))
	config.OtlpExporterURL = env.ParseString(prefixer("OTLP_EXPORTER_URL"))
	config.OtlpExporterProtocol = env.ParseString(prefixer("OTLP_PROTOCOL"))
	config.Pprof = helpers.FromPtr(env.ParseBool(prefixer("PPROF")))
	config.PprofPort = helpers.WithDefaultPtr(env.ParseInt(prefixer("PPROF_PORT")), 9000)
	return config
}
