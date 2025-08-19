package main

import (
	"fmt"
	"os"

	cc "github.com/AfterShip/config-center-sdk-go"
	ccAPI "github.com/AfterShip/config-center-sdk-go/api"
)

type Config struct {
	ChConfig *ChConfig      `config:"db-auth.ch.infra"`
	Extra    []*ccAPI.Entry `config:"*"`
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
	cfg := new(Config)
	cfg.ChConfig = &ChConfig{}
	if err := cc.Once(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	env := os.Getenv("NODE_ENV")

	if err := os.Setenv("EXTERNAL_CH_PASSWORD", cfg.ChConfig.Password); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to set env var %q: %v\n", "EXTERNAL_CH_PASSWORD", err)
		os.Exit(1)
	}
	if err := os.Setenv("EXTERNAL_CH_USER", cfg.ChConfig.User); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to set env var %q: %v\n", "EXTERNAL_CH_USER", err)
		os.Exit(1)
	}

	// Transform config to environment variables
	for _, entry := range cfg.Extra {
		if !inKeyList(entry.Key) {
			// Skip keys that are not in the list
			continue
		}
		// add debug log
		if env == "testing" || env == "development" {
			fmt.Printf("Setting environment variable %q to %d\n", entry.Key, len(entry.Value))
		}
		// only support string values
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
