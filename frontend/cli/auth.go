package cli

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"mangahub/frontend/cli/api"
)

func authCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "auth", Short: "Register, log in and out"}

	var username, email, password string
	register := &cobra.Command{
		Use:     "register",
		Short:   "Create an account (prompts for the password)",
		Example: "  mangahub auth register --username johndoe --email john@example.com",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if password == "" {
				if password, err = readPassword("Password: "); err != nil {
					return err
				}
				confirm, err := readPassword("Confirm password: ")
				if err != nil {
					return err
				}
				if confirm != password {
					return errors.New("passwords do not match")
				}
			}
			resp, err := newAPI(cfg).Register(username, email, password)
			if api.StatusOf(err) == http.StatusConflict {
				return withHint(fmt.Errorf("registration failed: %w", err), "Try: mangahub auth login --username %s", username)
			}
			if err != nil {
				return fmt.Errorf("registration failed: %w", err)
			}
			cfg.Username, cfg.Token = resp.User.Username, resp.Token
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Println("Account created successfully!")
			fmt.Printf("  User ID:  %d\n  Username: %s\n", resp.User.ID, resp.User.Username)
			if resp.User.Email != "" {
				fmt.Printf("  Email:    %s\n", resp.User.Email)
			}
			fmt.Printf("  Created:  %s\n\nYou are now logged in. Try: mangahub manga search \"one piece\"\n", dateTime(resp.User.CreatedAt))
			return nil
		},
	}
	register.Flags().StringVar(&username, "username", "", "3-30 letters, digits or underscores")
	register.Flags().StringVar(&email, "email", "", "email address (optional)")
	register.Flags().StringVar(&password, "password", "", "password (prompted when omitted)")
	register.MarkFlagRequired("username")

	var loginUser, loginEmail, loginPass string
	login := &cobra.Command{
		Use:     "login",
		Short:   "Log in with your username or email (prompts for the password)",
		Example: "  mangahub auth login --username johndoe",
		RunE: func(cmd *cobra.Command, args []string) error {
			if loginUser == "" {
				loginUser = loginEmail
			}
			if loginUser == "" {
				return errors.New("give --username or --email")
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if loginPass == "" {
				if loginPass, err = readPassword("Password: "); err != nil {
					return err
				}
			}
			cfg.Token = ""
			resp, err := newAPI(cfg).Login(loginUser, loginPass)
			switch api.StatusOf(err) {
			case 0:
				if err != nil {
					return fmt.Errorf("login failed: %w", err)
				}
			case http.StatusNotFound:
				return withHint(fmt.Errorf("login failed: %w", err), "Try: mangahub auth register --username %s", loginUser)
			case http.StatusUnauthorized:
				return withHint(fmt.Errorf("login failed: %w", err), "Check your username and password")
			default:
				return fmt.Errorf("login failed: %w", err)
			}
			cfg.Username, cfg.Token = resp.User.Username, resp.Token
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("Login successful! Welcome back, %s!\n", resp.User.Username)
			fmt.Printf("  Role:          %s\n  Token expires: %s (%s)\n", resp.User.Role,
				dateTime(resp.ExpiresAt), time.Until(time.Unix(resp.ExpiresAt, 0)).Round(time.Minute))
			return nil
		},
	}
	login.Flags().StringVar(&loginUser, "username", "", "username")
	login.Flags().StringVar(&loginEmail, "email", "", "email, instead of the username")
	login.Flags().StringVar(&loginPass, "password", "", "password (prompted when omitted)")

	logout := &cobra.Command{
		Use:     "logout",
		Aliases: []string{"clear"},
		Short:   "Forget the stored token",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			cfg.Token, cfg.Username = "", ""
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Println("Logged out.")
			return nil
		},
	}

	status := &cobra.Command{
		Use:   "status",
		Short: "Show who is logged in",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if cfg.Token == "" {
				fmt.Println("Not logged in.")
				return nil
			}
			me, err := newAPI(cfg).Me()
			if err != nil {
				return err
			}
			fmt.Printf("Logged in as %s (id %d, role %s)\n", me.User.Username, me.User.ID, me.User.Role)
			fmt.Printf("Token expires: %s\n", dateTime(me.ExpiresAt))
			return nil
		},
	}

	refresh := &cobra.Command{
		Use:   "refresh",
		Short: "Renew the stored token before it expires",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			resp, err := newAPI(cfg).Refresh()
			if err != nil {
				return err
			}
			cfg.Username, cfg.Token = resp.User.Username, resp.Token
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("Token renewed for %s, expires %s\n", resp.User.Username, dateTime(resp.ExpiresAt))
			return nil
		},
	}

	cmd.AddCommand(register, login, logout, status, refresh)
	return cmd
}
