package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/automatio-co/cli/internal/api"
	"github.com/automatio-co/cli/internal/auth"
)

func (a *app) loginCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Check an API key and keep it on this computer",
		Long: `Asks for an API key, checks it and keeps it in the keyring of this computer
(macOS Keychain, Windows Credential Manager, Secret Service on Linux). A computer
without a keyring gets a file that only you can read.

Make a key at ` + api.KeysURL + `

Without a terminal the key is read from standard input. In CI you need no login:
set ` + auth.EnvName + `, which always wins over a saved key.`,
		Example: "  automatio login\n  automatio login < key.txt",
		Args:    args(cobra.NoArgs),
		RunE: func(command *cobra.Command, _ []string) error {
			var typed string
			var err error
			if a.inTTY {
				a.note("Make a key at %s", api.KeysURL)
				_, _ = fmt.Fprint(a.err, "Paste it here (it stays hidden): ")
				typed, err = a.secret()
			} else {
				var piped []byte
				piped, err = io.ReadAll(io.LimitReader(a.in, 4096))
				typed = string(piped)
			}
			if err != nil {
				return fmt.Errorf("could not read the key: %w", err)
			}
			key := strings.TrimSpace(typed)
			if key == "" {
				return errors.New("no key given")
			}
			if err := checkKey(key); err != nil {
				return err
			}
			raw, err := a.client(key).Me(command.Context())
			if err != nil {
				return err
			}
			where, err := auth.Save(key)
			if err != nil {
				return fmt.Errorf("the key works, but could not be saved: %w", err)
			}
			a.info("Signed in with the key %q. It is kept in %s.", line(parseKey(raw).Key.Name), where)
			if _, source, err := auth.Load(); err == nil && source == auth.FromEnv {
				a.info("%s is set too, and it wins over the saved key.", auth.EnvName)
			}
			return nil
		},
	}
}

func (a *app) logoutCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the saved API key from this computer",
		Long:  "Removes the saved API key from this computer. The key itself stays valid:\ndelete it at " + api.KeysURL,
		Args:  args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			if err := auth.Remove(); err != nil {
				return fmt.Errorf("could not remove the key: %w", err)
			}
			a.info("The key is no longer on this computer. It stays valid until you delete it at %s", api.KeysURL)
			return nil
		},
	}
}

type keyInfo struct {
	Key struct {
		Name string `json:"name"`
	} `json:"key"`
	Capabilities struct {
		Tools struct {
			Access  string   `json:"access"`
			Granted []string `json:"granted"`
		} `json:"tools"`
		Agent struct {
			Granted   bool     `json:"granted"`
			RunBudget *float64 `json:"runBudgetCredits"`
		} `json:"agent"`
	} `json:"capabilities"`
	Limits struct {
		Budget    *float64 `json:"budgetCredits"`
		Spent     float64  `json:"spentCredits"`
		Remaining *float64 `json:"remainingCredits"`
	} `json:"limits"`
}

func parseKey(raw json.RawMessage) keyInfo {
	var info keyInfo
	_ = json.Unmarshal(raw, &info)
	return info
}

func (a *app) meCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "me",
		Aliases: []string{"whoami"},
		Short:   "Show what your API key may do and what it has spent",
		Long:    "Shows the name of your API key, what it may do and what it has spent. Costs nothing.",
		Args:    args(cobra.NoArgs),
		RunE: func(command *cobra.Command, _ []string) error {
			client, err := a.connect()
			if err != nil {
				return err
			}
			raw, err := client.Me(command.Context())
			if err != nil {
				return err
			}
			if a.json {
				return a.printJSON(raw)
			}
			info := parseKey(raw)
			_, source, _ := a.loadKey()
			tasks := "no (switch on \"Agent runs\" for this key at " + api.KeysURL + ")"
			if info.Capabilities.Agent.Granted {
				tasks = "yes"
				if budget := info.Capabilities.Agent.RunBudget; budget != nil {
					tasks += ", at most " + credits(*budget) + " each"
				}
			}
			spent := credits(info.Limits.Spent)
			if info.Limits.Budget != nil {
				spent += " of " + credits(*info.Limits.Budget)
			}
			tools := info.Capabilities.Tools.Access
			if len(info.Capabilities.Tools.Granted) > 0 && tools != "all" {
				tools = strings.Join(info.Capabilities.Tools.Granted, ", ")
			}
			return a.print(fmt.Sprintf("Key:    %s\nFrom:   %s\nTasks:  %s\nTools:  %s\nSpent:  %s", line(info.Key.Name), source, tasks, line(tools), spent))
		},
	}
}
