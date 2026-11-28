package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// cliConfig is stored as JSON in ~/.mangahub/<profile>.json.
type cliConfig struct {
	HTTPURL  string `json:"http_url"`
	GRPCAddr string `json:"grpc_addr"`
	TCPAddr  string `json:"tcp_addr"`
	UDPAddr  string `json:"udp_addr"`
	Device   string `json:"device"` // name shown to your other devices during TCP sync
	Username string `json:"username"`
	Token    string `json:"token"`
}

func defaultConfig() cliConfig {
	device, _ := os.Hostname()
	if device == "" {
		device = "cli"
	}
	return cliConfig{
		HTTPURL:  "http://localhost:8080",
		GRPCAddr: "localhost:50051",
		TCPAddr:  "localhost:9090",
		UDPAddr:  "localhost:9091",
		Device:   strings.ToLower(device),
	}
}

func configFile() (string, error) {
	if configPath != "" {
		return configPath, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".mangahub", profile+".json"), nil
}

// loadConfig reads the config file, falling back to defaults for anything missing.
func loadConfig() (cliConfig, error) {
	cfg := defaultConfig()
	path, err := configFile()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func saveConfig(cfg cliConfig) error {
	path, err := configFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(path, append(data, '\n'), 0o600) // holds the token
}

// requireLogin returns the config of a logged-in user.
func requireLogin() (cliConfig, error) {
	cfg, err := loadConfig()
	if err != nil {
		return cfg, err
	}
	if cfg.Token == "" {
		return cfg, withHint(errors.New("you are not logged in"), "Run: mangahub auth login --username <name>")
	}
	return cfg, nil
}

func wsURL(cfg cliConfig) string {
	u := strings.TrimSuffix(cfg.HTTPURL, "/")
	u = strings.Replace(u, "https://", "wss://", 1)
	u = strings.Replace(u, "http://", "ws://", 1)
	return u + "/ws/chat"
}

// settable maps the keys of "config set" to fields.
func settable(cfg *cliConfig) map[string]*string {
	return map[string]*string{
		"http_url":  &cfg.HTTPURL,
		"grpc_addr": &cfg.GRPCAddr,
		"tcp_addr":  &cfg.TCPAddr,
		"udp_addr":  &cfg.UDPAddr,
		"device":    &cfg.Device,
	}
}

func initCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Create the config file with default server addresses",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if err := saveConfig(cfg); err != nil {
				return err
			}
			path, _ := configFile()
			fmt.Println("Config written to", path)
			return nil
		},
	}
}

func configCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Show or change the CLI configuration"}
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			path, _ := configFile()
			fmt.Println("File:", path)
			keys := []string{}
			fields := settable(&cfg)
			for k := range fields {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Printf("  %-10s %s\n", k, *fields[k])
			}
			login := "(not logged in)"
			if cfg.Token != "" {
				login = cfg.Username
			}
			fmt.Printf("  %-10s %s\n", "user", login)
			return nil
		},
	}, &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Change a setting: http_url, grpc_addr, tcp_addr, udp_addr or device",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			field, ok := settable(&cfg)[args[0]]
			if !ok {
				return fmt.Errorf("unknown key %q", args[0])
			}
			*field = args[1]
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("%s = %s\n", args[0], args[1])
			return nil
		},
	}, &cobra.Command{
		Use:   "reset",
		Short: "Restore the default addresses (keeps your login)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			fresh := defaultConfig()
			fresh.Username, fresh.Token = cfg.Username, cfg.Token
			return saveConfig(fresh)
		},
	})
	return cmd
}
