package main

import (
	"fmt"
	"os"
	"strings"

	cc "github.com/AfterShip/config-center-sdk-go"
	ccAPI "github.com/AfterShip/config-center-sdk-go/api"
)

type Config struct {
	ChConfig    *ChConfig      `config:"db-auth.ch.infra"`
	KafkaConfig *KafkaConfig   `config:"db-auth.kafka.kafka-01.pltf-ib-otel-collector"`
	Extra       []*ccAPI.Entry `config:"*"`
}

type TestingConfig struct {
	ChConfig    *ChConfig      `config:"db-auth.ch.infra"`
	KafkaConfig *KafkaConfig   `config:"db-auth.kafka.kafka-01.pltf-ib-otel-collector"`
	Extra       []*ccAPI.Entry `config:"*"`
}

type ProductionConfig struct {
	ChConfig    *ChConfig      `config:"db-auth.ch.pltf-ib-otel-collector"`
	KafkaConfig *KafkaConfig   `config:"db-auth.kafka.infra-vector.pltf-ib-otel-collector"`
	Extra       []*ccAPI.Entry `config:"*"`
}

type ConsumerTestingConfig struct {
	ChConfig    *ChConfig      `config:"db-auth.ch.aftership-test"`
	KafkaConfig *KafkaConfig   `config:"db-auth.kafka.kafka-01.pltf-ib-otel-consumer"`
	Extra       []*ccAPI.Entry `config:"*"`
}

func (c *ConsumerTestingConfig) toConfig() Config {
	return Config{
		ChConfig:    c.ChConfig,
		KafkaConfig: c.KafkaConfig,
		Extra:       c.Extra,
	}
}

func (c *ConsumerTestingConfig) setPointer() {
	if c.ChConfig == nil {
		c.ChConfig = &ChConfig{}
	}
	if c.KafkaConfig == nil {
		c.KafkaConfig = &KafkaConfig{}
	}
}

type ConsumerProductionConfig struct {
	ChConfig    *ChConfig      `config:"db-auth.ch.logs"`
	KafkaConfig *KafkaConfig   `config:"db-auth.kafka.infra-vector.pltf-ib-otel-consumer"`
	Extra       []*ccAPI.Entry `config:"*"`
}

func (c *ConsumerProductionConfig) toConfig() Config {
	return Config{
		ChConfig:    c.ChConfig,
		KafkaConfig: c.KafkaConfig,
		Extra:       c.Extra,
	}
}

func (c *ConsumerProductionConfig) setPointer() {
	if c.ChConfig == nil {
		c.ChConfig = &ChConfig{}
	}
	if c.KafkaConfig == nil {
		c.KafkaConfig = &KafkaConfig{}
	}
}

func (c *TestingConfig) toConfig() Config {
	return Config{
		ChConfig:    c.ChConfig,
		KafkaConfig: c.KafkaConfig,
		Extra:       c.Extra,
	}
}

func (c *TestingConfig) setPointer() {
	if c.ChConfig == nil {
		c.ChConfig = &ChConfig{}
	}
	if c.KafkaConfig == nil {
		c.KafkaConfig = &KafkaConfig{}
	}
}

func (c *ProductionConfig) toConfig() Config {
	return Config{
		ChConfig:    c.ChConfig,
		KafkaConfig: c.KafkaConfig,
		Extra:       c.Extra,
	}
}

func (c *ProductionConfig) setPointer() {
	if c.ChConfig == nil {
		c.ChConfig = &ChConfig{}
	}
	if c.KafkaConfig == nil {
		c.KafkaConfig = &KafkaConfig{}
	}
}

type ConfigTransformer interface {
	toConfig() Config
	setPointer()
}

type KafkaConfig struct {
	Host      string `mapstructure:"host"`
	Username  string `mapstructure:"username"`
	Password  string `mapstructure:"password"`
	Mechanism string `mapstructure:"mechanism"`
}

type ChConfig struct {
	Host     string `mapstructure:"host"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
}

/*
1. load config from config center
2. transform config to environment variables
*/
func main() {
	env := os.Getenv("NODE_ENV")
	var cfgt ConfigTransformer
	appName := os.Getenv("APP_NAME")
	if strings.Contains(appName, "otel-consumer") {
		if env == "staging" || env == "production" {
			cfgt = new(ConsumerProductionConfig)
		} else {
			cfgt = new(ConsumerTestingConfig)
		}
	} else {
		if env == "staging" || env == "production" {
			cfgt = new(ProductionConfig)
		} else {
			cfgt = new(TestingConfig)
		}
	}
	cfgt.setPointer()
	if err := cc.Once(cfgt); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}
	cfg := cfgt.toConfig()

	if cfg.ChConfig == nil {
		fmt.Fprintf(os.Stderr, "Clickhouse config is nil\n")
		os.Exit(1)
	}
	if err := cfg.ChConfig.setEnv(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to set clickhouse config: %v\n", err)
		os.Exit(1)
	}
	if cfg.KafkaConfig != nil {
		if err := cfg.KafkaConfig.setEnv(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to set kafka config: %v\n", err)
			os.Exit(1)
		}
	}

	// if err := setOtherEnv(); err != nil {
	// 	fmt.Fprintf(os.Stderr, "Failed to set other env vars: %v\n", err)
	// 	os.Exit(1)
	// }

	// Transform config to environment variables
	for _, entry := range cfg.Extra {
		fmt.Printf("Setting environment variable %q to %d\n", entry.Key, len(entry.Value))
		// only support string values
		if entry.Type == "secret" || entry.Encoding == "json" {
			continue
		}
		if err := os.Setenv(entry.Key, entry.Value); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to set env var %q: %v\n", entry.Key, err)
			os.Exit(1)
		}
	}
	// 将当前环境写入文件，否则无法在其他子进程中读取
	file, err := os.Create("/tmp/env_vars")
	if err != nil {
		panic(err)
	}
	defer file.Close()

	// 写入所有环境变量
	for _, env := range os.Environ() {
		fmt.Fprintln(file, env)
	}
}

func (cfg *ChConfig) setEnv() error {
	if err := os.Setenv("EXTERNAL_CH_PASSWORD", cfg.Password); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "EXTERNAL_CH_PASSWORD", err)
	}
	if err := os.Setenv("EXTERNAL_CH_USER", cfg.User); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "EXTERNAL_CH_USER", err)
	}
	return nil
}

func (cfg *KafkaConfig) setEnv() error {
	if err := os.Setenv("KAFKA_HOST", cfg.Host); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "KAFKA_HOST", err)
	}
	if err := os.Setenv("KAFKA_USERNAME", cfg.Username); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "KAFKA_USERNAME", err)
	}
	if err := os.Setenv("KAFKA_PASSWORD", cfg.Password); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "KAFKA_PASSWORD", err)
	}
	if err := os.Setenv("KAFKA_MECHANISM", cfg.Mechanism); err != nil {
		return fmt.Errorf("failed to set env var %q: %w", "KAFKA_MECHANISM", err)
	}
	return nil
}

// var productionMapEnv = map[string]string{
// 	"KAFKA_CONSUMER_GROUP_ID": "cg-ib-otel-logs-v2",
// 	"TEMPO_HOST":              "tempo-prod-tempo-stack-1-distributor.monitoring.svc.cluster.local:4317",
// }

// var testingMapEnv = map[string]string{
// 	"KAFKA_CONSUMER_GROUP_ID": "cg-ib-otel-logs-v1",
// 	"TEMPO_HOST":              "tempo-simplest-distributor.default.svc.cluster.local:4317",
// }

// func setOtherEnv() error {
// 	env := os.Getenv("NODE_ENV")
// 	if env == "staging" || env == "production" {
// 		return setEnvFromMap(productionMapEnv)
// 	}
// 	return setEnvFromMap(testingMapEnv)
// }

// func setEnvFromMap(envMap map[string]string) error {
// 	for key, value := range envMap {
// 		if err := os.Setenv(key, value); err != nil {
// 			return fmt.Errorf("failed to set env var %q: %w", key, err)
// 		}
// 	}
// 	return nil
// }

func inKeyList(key string) bool {
	keyList := []string{
		"EXTERNAL_CH_PASSWORD",
	}
	for _, k := range keyList {
		if k == key {
			return true
		}
	}
	return false
}
