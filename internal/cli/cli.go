// Package cli is the command line of Automatio.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/automatio-co/cli/internal/api"
	"github.com/automatio-co/cli/internal/auth"
)

// Version is set by the release build.
var Version = ""

// Exit codes. They are part of the interface: scripts rely on them.
const (
	exitOK           = 0
	exitFailed       = 1
	exitUsage        = 2
	exitNeedsAnswer  = 3
	exitStillRunning = 4
	exitInterrupted  = 130
)

// exit is an error with its own exit code.
type exit struct {
	code int
	text string
}

func (e *exit) Error() string { return e.text }

// app holds what a command needs, so that tests can replace it.
type app struct {
	in      io.Reader
	out     io.Writer
	err     io.Writer
	json    bool
	quiet   bool
	outTTY  bool
	errTTY  bool
	inTTY   bool
	client  func(key string) *api.Client
	secret  func() (string, error)
	loadKey func() (string, string, error)
}

func newApp() *app {
	a := &app{
		in:      os.Stdin,
		out:     os.Stdout,
		err:     os.Stderr,
		inTTY:   term.IsTerminal(int(os.Stdin.Fd())),
		outTTY:  term.IsTerminal(int(os.Stdout.Fd())),
		errTTY:  term.IsTerminal(int(os.Stderr.Fd())),
		loadKey: auth.Load,
	}
	a.client = func(key string) *api.Client {
		return api.New(key, "automatio-cli/"+version()+" ("+runtime.GOOS+"; "+runtime.GOARCH+")")
	}
	a.secret = func() (string, error) {
		typed, err := term.ReadPassword(int(os.Stdin.Fd()))
		_, _ = fmt.Fprintln(os.Stderr)
		return string(typed), err
	}
	return a
}

func version() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "dev"
}

// Main runs the program and returns its exit code.
func Main() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return newApp().run(ctx, os.Args[1:])
}

// Root returns the command tree, for the completions and the man pages.
func Root() *cobra.Command { return newApp().root() }

func (a *app) run(ctx context.Context, args []string) int {
	root := a.root()
	root.SetArgs(args)
	root.SetIn(a.in)
	root.SetOut(a.out)
	root.SetErr(a.err)
	command, err := root.ExecuteContextC(ctx)
	if err == nil {
		return exitOK
	}
	var e *exit
	if errors.As(err, &e) {
		if e.text != "" {
			a.note("%s", clean(e.text))
		}
		return e.code
	}
	if errors.Is(err, context.Canceled) {
		a.note("Stopped.")
		return exitInterrupted
	}
	var usage *usageError
	if errors.As(err, &usage) || strings.HasPrefix(err.Error(), "unknown command") {
		a.note("Error: %s", clean(err.Error()))
		a.note("See `%s --help`.", command.CommandPath())
		return exitUsage
	}
	a.note("Error: %s", clean(err.Error()))
	return exitFailed
}

// usageError is a mistake in the command line.
type usageError struct{ error }

func usagef(format string, args ...any) error {
	return &usageError{fmt.Errorf(format, args...)}
}

// args turns cobra's argument checks into usage errors.
func args(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(command *cobra.Command, given []string) error {
		if err := check(command, given); err != nil {
			return &usageError{err}
		}
		return nil
	}
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use:   "automatio",
		Short: "Give tasks to an Automatio agent from the terminal",
		Long: `Automatio is one AI agent for automation, coding and research.
Describe a job in plain words; the agent works on it and brings back the result.

Start with:
  automatio login
  automatio run "Compare the pricing pages of three uptime monitors"

Exit codes: 0 done, 1 failed or refused, 2 wrong use, 3 the agent asks
something, 4 the task still runs, 130 stopped with Ctrl+C.`,
		Version:       version(),
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetVersionTemplate("automatio {{.Version}}\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &usageError{err} })
	root.PersistentFlags().BoolVar(&a.json, "json", false, "print the answer of the API as JSON")
	root.PersistentFlags().BoolVarP(&a.quiet, "quiet", "q", false, "print the result and errors only")
	root.AddCommand(a.loginCommand(), a.logoutCommand(), a.meCommand(), a.runCommand(), a.getCommand(), a.listCommand(),
		a.searchCommand(), a.readCommand(), a.screenshotCommand())
	return root
}

// connect returns a client with the person's key.
func (a *app) connect() (*api.Client, error) {
	key, _, err := a.loadKey()
	if errors.Is(err, auth.ErrNoKey) {
		return nil, fmt.Errorf("no API key yet. Make one at %s, then run `automatio login` or set %s", api.KeysURL, auth.EnvName)
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the saved API key: %w", err)
	}
	if err := checkKey(key); err != nil {
		return nil, err
	}
	return a.client(key), nil
}

func checkKey(key string) error {
	if !strings.HasPrefix(key, "aut_") || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return fmt.Errorf("this is not an Automatio API key: a key starts with aut_. Make one at %s", api.KeysURL)
	}
	return nil
}
