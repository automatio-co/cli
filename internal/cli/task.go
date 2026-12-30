package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/automatio-co/cli/internal/api"
)

type waiting struct {
	timeout time.Duration
	output  string
}

func (w *waiting) flags(command *cobra.Command) {
	command.Flags().DurationVar(&w.timeout, "timeout", 30*time.Minute, "how long to wait; the task itself goes on")
	command.Flags().StringVarP(&w.output, "output", "o", "", "write the result to this file")
}

func (a *app) runCommand() *cobra.Command {
	var (
		wait       waiting
		file       string
		continueID string
		model      string
		noWait     bool
		idFile     string
	)
	command := &cobra.Command{
		Use:   "run <goal>",
		Short: "Give the agent a task and wait for the result",
		Long: `Gives the agent a task in plain words, waits, and prints the result.
A task takes from ten seconds to many minutes. It runs at Automatio, so it goes
on when you press Ctrl+C or close the terminal: the program prints the command
that picks it up again.

Your API key needs "Agent runs" switched on.`,
		Example: `  automatio run "List the breaking changes in the last three Node.js releases"
  automatio run --file goal.md --output report.md
  git log --oneline v1.0..HEAD | automatio run --file - "Write release notes from these commits"
  automatio run --continue <task id> "Now as a table"
  automatio run --no-wait "Compare five uptime monitors"`,
		Args: args(cobra.ArbitraryArgs),
		RunE: func(command *cobra.Command, words []string) error {
			goal := strings.TrimSpace(strings.Join(words, " "))
			if file != "" {
				text, err := a.readGoal(file)
				if err != nil {
					return err
				}
				goal = strings.TrimSpace(goal + "\n\n" + text)
			}
			if goal == "" {
				return usagef("tell the agent what to do, for example: automatio run \"Find three alternatives to cron\"")
			}
			if wait.timeout <= 0 {
				return usagef("--timeout must be longer than 0; use --no-wait to only start the task")
			}
			client, err := a.connect()
			if err != nil {
				return err
			}
			task, err := client.StartTask(command.Context(), api.StartOptions{
				Goal: goal, ContinueID: continueID, Model: model, IdempotencyKey: api.NewIdempotencyKey(),
			})
			if err != nil {
				return err
			}
			if idFile != "" {
				if err := save(idFile, []byte(task.JobID+"\n")); err != nil {
					a.note("%s", clean(err.Error()))
				}
			}
			if noWait {
				if a.json {
					return a.printJSON(task.Raw)
				}
				a.info("The task runs. Get the result with: automatio get %s --wait", line(task.JobID))
				return a.print(task.JobID)
			}
			a.info("Started task %s", line(task.JobID))
			return a.follow(command.Context(), client, task, wait)
		},
	}
	wait.flags(command)
	command.Flags().StringVarP(&file, "file", "f", "", "read the goal, or more text for it, from a file (- for standard input)")
	command.Flags().StringVarP(&continueID, "continue", "c", "", "go on from this earlier task")
	command.Flags().StringVar(&model, "model", "", "run on this AI model instead of your default")
	command.Flags().BoolVar(&noWait, "no-wait", false, "start the task, print its id and return")
	command.Flags().StringVar(&idFile, "id-file", "", "write the id of the task to this file as soon as it has started")
	command.MarkFlagsMutuallyExclusive("no-wait", "output")
	return command
}

func (a *app) readGoal(file string) (string, error) {
	if file == "-" {
		text, err := io.ReadAll(a.in)
		return string(text), err
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("could not read the goal: %w", err)
	}
	return string(text), nil
}

func (a *app) getCommand() *cobra.Command {
	var wait waiting
	var stay bool
	command := &cobra.Command{
		Use:     "get <task id>",
		Short:   "Get the result of a task, or pick up a running one",
		Example: "  automatio get <task id>\n  automatio get <task id> --wait",
		Args:    args(cobra.ExactArgs(1)),
		RunE: func(command *cobra.Command, given []string) error {
			if stay && wait.timeout <= 0 {
				return usagef("--timeout must be longer than 0")
			}
			client, err := a.connect()
			if err != nil {
				return err
			}
			task, err := client.GetTask(command.Context(), given[0])
			if err != nil {
				return err
			}
			if stay {
				return a.follow(command.Context(), client, task, wait)
			}
			return a.finish(task, wait.output, 0)
		},
	}
	wait.flags(command)
	command.Flags().BoolVarP(&stay, "wait", "w", false, "wait until the task has ended")
	return command
}

// follow waits for the task and shows that it is alive.
func (a *app) follow(ctx context.Context, client *api.Client, task *api.Task, wait waiting) error {
	limit, stop := context.WithTimeout(ctx, wait.timeout)
	defer stop()
	start := time.Now()
	progress := a.progress(start)
	last, err := client.WaitTask(limit, task, progress.update)
	progress.stop()
	resume := "automatio get " + line(task.JobID) + " --wait"
	switch {
	case ctx.Err() != nil:
		return &exit{exitInterrupted, "Stopped waiting. The task goes on; pick it up with: " + resume}
	case errors.Is(err, context.DeadlineExceeded) && limit.Err() != nil:
		if a.json {
			if err := a.printJSON(last.Raw); err != nil {
				return err
			}
		}
		return &exit{exitStillRunning, fmt.Sprintf("The task still runs after %s. Pick it up with: %s", duration(wait.timeout), resume)}
	case err != nil:
		return fmt.Errorf("%w\nThe task may still run. Pick it up with: %s", err, resume)
	}
	return a.finish(last, wait.output, time.Since(start))
}

// finish prints the task and turns its status into an exit code.
func (a *app) finish(task *api.Task, output string, took time.Duration) error {
	content := task.Result
	if a.json {
		content = string(task.Raw)
	}
	switch {
	case output != "" && task.Status == "completed" && task.ResultWithheld == "":
		if !a.json && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		if err := save(output, []byte(content)); err != nil {
			return fmt.Errorf("%w\nThe result is kept: automatio get %s", err, line(task.JobID))
		}
	case a.json:
		if err := a.printJSON(task.Raw); err != nil {
			return err
		}
	case task.Status == "completed" && task.Result != "":
		if err := a.print(task.Result); err != nil {
			return err
		}
	}
	id := line(task.JobID)
	switch task.Status {
	case "completed":
		if task.ResultWithheld != "" {
			return &exit{exitFailed, "The task is done, but its result is not given to API keys, because it may hold Google data of the key's owner. Read it at " + api.DefaultBaseURL}
		}
		done := "Done"
		if took > 0 {
			done += " in " + duration(took)
		}
		if output != "" {
			done += ", written to " + output
		}
		a.info("%s. %s. Task %s", done, credits(task.CreditsSpent), id)
		return nil
	case "awaiting_input":
		return &exit{exitNeedsAnswer, "The agent waits for an answer" + question(task.AwaitingInput) + "\nAnswer it at " + api.DefaultBaseURL + ", then run: automatio get " + id + " --wait"}
	case "running":
		return &exit{exitStillRunning, "The task still runs (" + credits(task.CreditsSpent) + " so far). Wait for it with: automatio get " + id + " --wait"}
	case "failed", "cancelled":
		text := "The task " + map[string]string{"failed": "failed", "cancelled": "was cancelled"}[task.Status] + " (" + credits(task.CreditsSpent) + ")."
		if task.Result != "" {
			text += " " + task.Result
		}
		return &exit{exitFailed, text}
	}
	return &exit{exitFailed, "The task has a status this program does not know: " + line(task.Status)}
}

// question shows what the agent asks, when the API says it.
func question(asked *api.AwaitingInput) string {
	if asked == nil || len(asked.Input) == 0 || string(asked.Input) == "null" {
		return "."
	}
	var text string
	if json.Unmarshal(asked.Input, &text) == nil && text != "" {
		return ": " + text
	}
	var fields struct {
		Question  string `json:"question"`
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
	}
	if json.Unmarshal(asked.Input, &fields) == nil {
		var all []string
		if fields.Question != "" {
			all = append(all, fields.Question)
		}
		for _, q := range fields.Questions {
			all = append(all, q.Question)
		}
		if len(all) > 0 {
			return ": " + strings.Join(all, " ")
		}
	}
	return ": " + string(asked.Input)
}

func (a *app) listCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your newest tasks",
		Args:    args(cobra.NoArgs),
		RunE: func(command *cobra.Command, _ []string) error {
			client, err := a.connect()
			if err != nil {
				return err
			}
			raw, err := client.Tasks(command.Context())
			if err != nil {
				return err
			}
			if a.json {
				return a.printJSON(raw)
			}
			var answer struct {
				Jobs []struct {
					JobID     string    `json:"jobId"`
					Title     string    `json:"title"`
					Status    string    `json:"status"`
					Credits   float64   `json:"creditsSpent"`
					CreatedAt time.Time `json:"createdAt"`
				} `json:"jobs"`
			}
			if err := json.Unmarshal(raw, &answer); err != nil {
				return errors.New("Automatio sent an answer this program does not understand; a newer version may help")
			}
			if len(answer.Jobs) == 0 {
				a.info("No tasks yet. Start one with: automatio run \"...\"")
				return nil
			}
			table := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(table, "TASK\tSTATUS\tCREDITS\tSTARTED\tTITLE")
			for _, job := range answer.Jobs {
				title := []rune(line(job.Title))
				if len(title) > 60 {
					title = append(title[:57], []rune("...")...)
				}
				_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", line(job.JobID), line(job.Status), strings.Fields(credits(job.Credits))[0], job.CreatedAt.Local().Format("2006-01-02 15:04"), string(title))
			}
			return table.Flush()
		},
	}
}
