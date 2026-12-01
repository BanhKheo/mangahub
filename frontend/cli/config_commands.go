package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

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
