package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

var errAnswer = errors.New("Automatio sent an answer this program does not understand; a newer version may help")

// address completes a web address: example.com becomes https://example.com.
func address(given string) (string, error) {
	given = strings.TrimSpace(given)
	if !strings.Contains(given, "://") {
		given = "https://" + given
	}
	parsed, err := url.Parse(given)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", usagef("%q is not a web address", given)
	}
	return parsed.String(), nil
}

func (a *app) searchCommand() *cobra.Command {
	var country, language string
	command := &cobra.Command{
		Use:     "search <words>",
		Short:   "Search the web",
		Long:    "Searches the web and prints titles, addresses and short previews. One credit per search.",
		Example: "  automatio search \"postgres connection pooling\"\n  automatio search --country de --language de \"wärmepumpe förderung\"",
		Args:    args(cobra.MinimumNArgs(1)),
		RunE: func(command *cobra.Command, words []string) error {
			params := map[string]any{"query": strings.Join(words, " ")}
			if country != "" {
				params["country"] = strings.ToLower(country)
			}
			if language != "" {
				params["language"] = strings.ToLower(language)
			}
			client, err := a.connect()
			if err != nil {
				return err
			}
			raw, err := client.Tool(command.Context(), "web_search", params)
			if err != nil {
				return err
			}
			if a.json {
				return a.printJSON(raw)
			}
			var found struct {
				Results []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				} `json:"results"`
			}
			if err := json.Unmarshal(raw, &found); err != nil {
				return errAnswer
			}
			if len(found.Results) == 0 {
				a.info("Nothing found.")
				return nil
			}
			var text strings.Builder
			for i, result := range found.Results {
				if i > 0 {
					text.WriteString("\n")
				}
				fmt.Fprintf(&text, "%s\n%s\n", line(result.Title), line(result.URL))
				if preview := line(result.Description); preview != "" {
					text.WriteString(preview + "\n")
				}
			}
			return a.print(text.String())
		},
	}
	command.Flags().StringVar(&country, "country", "", "two-letter country of the results, for example us")
	command.Flags().StringVar(&language, "language", "", "two-letter language of the results, for example en")
	return command
}

func (a *app) readCommand() *cobra.Command {
	var output string
	command := &cobra.Command{
		Use:     "read <url>",
		Short:   "Read a web page as Markdown",
		Long:    "Reads a public web page and prints its main text as Markdown. One credit per page.",
		Example: "  automatio read https://example.com\n  automatio read example.com --output page.md",
		Args:    args(cobra.ExactArgs(1)),
		RunE: func(command *cobra.Command, given []string) error {
			link, err := address(given[0])
			if err != nil {
				return err
			}
			client, err := a.connect()
			if err != nil {
				return err
			}
			raw, err := client.Tool(command.Context(), "web_read_url", map[string]any{"url": link})
			if err != nil {
				return err
			}
			var page struct {
				Content string `json:"content"`
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return errAnswer
			}
			if output != "" {
				content := []byte(strings.TrimRight(page.Content, "\n") + "\n")
				if a.json {
					content = raw
				}
				if err := save(output, content); err != nil {
					return err
				}
				a.info("Written to %s", output)
				return nil
			}
			if a.json {
				return a.printJSON(raw)
			}
			return a.print(page.Content)
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "", "write the text to this file")
	return command
}

func (a *app) screenshotCommand() *cobra.Command {
	var (
		output   string
		device   string
		fullPage bool
		dark     bool
	)
	command := &cobra.Command{
		Use:   "screenshot <url>",
		Short: "Take a picture of a web page",
		Long: `Takes a picture of a public web page. With --output it writes a PNG file,
without it prints a link to the picture. Two credits per picture.`,
		Example: "  automatio screenshot https://example.com -o example.png\n  automatio screenshot example.com --device mobile --full-page -o phone.png",
		Args:    args(cobra.ExactArgs(1)),
		RunE: func(command *cobra.Command, given []string) error {
			link, err := address(given[0])
			if err != nil {
				return err
			}
			params := map[string]any{"url": link}
			switch device {
			case "":
			case "desktop", "tablet", "mobile":
				params["device"] = device
			default:
				return usagef("--device is desktop, tablet or mobile, not %q", device)
			}
			if fullPage {
				params["fullPage"] = true
			}
			if dark {
				params["darkMode"] = true
			}
			client, err := a.connect()
			if err != nil {
				return err
			}
			raw, err := client.Tool(command.Context(), "web_screenshot", params)
			if err != nil {
				return err
			}
			var shot struct {
				ScreenshotURL string `json:"screenshotUrl"`
			}
			if err := json.Unmarshal(raw, &shot); err != nil || shot.ScreenshotURL == "" {
				return errAnswer
			}
			if output != "" {
				picture, err := client.Image(command.Context(), shot.ScreenshotURL)
				if err == nil {
					err = save(output, picture)
				}
				if err != nil {
					return fmt.Errorf("%w\nThe picture is at %s", err, shot.ScreenshotURL)
				}
				a.info("Written to %s", output)
			}
			if a.json {
				return a.printJSON(raw)
			}
			if output == "" {
				return a.print(shot.ScreenshotURL)
			}
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "", "write the picture to this file (PNG)")
	command.Flags().StringVar(&device, "device", "", "desktop, tablet or mobile (default desktop)")
	command.Flags().BoolVar(&fullPage, "full-page", false, "take the whole page, not only the visible part")
	command.Flags().BoolVar(&dark, "dark", false, "show the page in its dark colours")
	_ = command.RegisterFlagCompletionFunc("device", cobra.FixedCompletions([]string{"desktop", "tablet", "mobile"}, cobra.ShellCompDirectiveNoFileComp))
	return command
}
