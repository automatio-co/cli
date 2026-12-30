// Package api is a small client for the Automatio API.
package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the only address a key is ever sent to.
	DefaultBaseURL = "https://automatio.ai"
	// KeysURL is the page where a person makes an API key.
	KeysURL = "https://automatio.ai/integrations?tab=api-keys"

	maxTries     = 5
	maxImageSize = 100 << 20
	maxBodySize  = 100 << 20
)

// Error is a refusal by the API. Its text says what to do about it.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Client talks to the API with one key.
type Client struct {
	BaseURL   string
	Key       string
	UserAgent string
	HTTP      *http.Client
	// Pause waits between two tries. Tests replace it.
	Pause func(ctx context.Context, d time.Duration) error
}

// New returns a client that sends the key to automatio.ai only.
func New(key, userAgent string) *Client {
	return &Client{
		BaseURL:   DefaultBaseURL,
		Key:       key,
		UserAgent: userAgent,
		HTTP: &http.Client{
			// A tool call may take up to three minutes (a slow page).
			Timeout: 200 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("the API answered with a redirect, which this program does not follow")
			},
		},
		Pause: Pause,
	}
}

// Pause waits for d or until ctx ends.
func Pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// AwaitingInput is what the agent asks for while a task waits for a person.
type AwaitingInput struct {
	Kind  string          `json:"kind"`
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}

// Task is a task and, once it has ended, its result.
type Task struct {
	JobID          string         `json:"jobId"`
	Status         string         `json:"status"`
	Result         string         `json:"result"`
	CreditsSpent   float64        `json:"creditsSpent"`
	Model          string         `json:"model"`
	AwaitingInput  *AwaitingInput `json:"awaitingInput"`
	ResultWithheld string         `json:"resultWithheld"`

	// Raw is the answer as the API sent it.
	Raw json.RawMessage `json:"-"`
}

// Ended reports whether the task no longer changes by itself.
func (t *Task) Ended() bool {
	switch t.Status {
	case "completed", "failed", "cancelled", "awaiting_input":
		return true
	}
	return false
}

// StartOptions describe a new task.
type StartOptions struct {
	Goal string
	// ContinueID is an earlier task whose conversation goes on.
	ContinueID string
	Model      string
	// IdempotencyKey makes a repeated start return the first task.
	IdempotencyKey string
}

// NewIdempotencyKey returns a fresh random key.
func NewIdempotencyKey() string {
	random := make([]byte, 16)
	_, _ = rand.Read(random) // never fails since Go 1.24
	return "cli-" + hex.EncodeToString(random)
}

// StartTask starts a task. It is safe to repeat with the same idempotency key.
func (c *Client) StartTask(ctx context.Context, o StartOptions) (*Task, error) {
	body := map[string]any{"goal": o.Goal, "idempotencyKey": o.IdempotencyKey}
	if o.ContinueID != "" {
		body["conversationId"] = o.ContinueID
	}
	if o.Model != "" {
		body["model"] = o.Model
	}
	return c.task(ctx, http.MethodPost, "/api/v1/agent", body)
}

// GetTask reads a task.
func (c *Client) GetTask(ctx context.Context, id string) (*Task, error) {
	return c.task(ctx, http.MethodGet, "/api/v1/agent/"+url.PathEscape(id), nil)
}

func (c *Client) task(ctx context.Context, method, path string, body any) (*Task, error) {
	raw, err := c.call(ctx, method, path, body, true)
	if err != nil {
		return nil, err
	}
	task := &Task{Raw: raw}
	if err := json.Unmarshal(raw, task); err != nil || task.JobID == "" {
		return nil, errors.New("Automatio sent an answer this program does not understand; a newer version may help")
	}
	return task, nil
}

// WaitTask asks for the task every few seconds until it ends or ctx is over.
// It returns the last known state together with the error of ctx.
func (c *Client) WaitTask(ctx context.Context, task *Task, onUpdate func(*Task)) (*Task, error) {
	wait := 3 * time.Second
	for !task.Ended() {
		if err := c.Pause(ctx, wait); err != nil {
			return task, err
		}
		next, err := c.GetTask(ctx, task.JobID)
		if err != nil {
			if ctx.Err() != nil {
				return task, ctx.Err()
			}
			return task, err
		}
		task = next
		if onUpdate != nil {
			onUpdate(task)
		}
		wait = 5 * time.Second
	}
	return task, nil
}

// Tasks lists the newest tasks.
func (c *Client) Tasks(ctx context.Context) (json.RawMessage, error) {
	return c.call(ctx, http.MethodGet, "/api/v1/agent/jobs", nil, true)
}

// Me describes the key: its name, what it may do and its limits. It is free.
func (c *Client) Me(ctx context.Context) (json.RawMessage, error) {
	return c.call(ctx, http.MethodGet, "/api/v1/me", nil, true)
}

// Tool runs one data tool and returns its `data`. A tool call costs credits
// each time, so only a call that was refused before it ran is repeated.
func (c *Client) Tool(ctx context.Context, name string, params map[string]any) (json.RawMessage, error) {
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/tools/"+name, params, false)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   string          `json:"error"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, errors.New("Automatio sent an answer this program does not understand; a newer version may help")
	}
	if answer.Success != nil && !*answer.Success || len(answer.Data) == 0 {
		if answer.Error == "" {
			answer.Error = "Automatio returned an answer without data."
		}
		return nil, &Error{Status: http.StatusOK, Message: answer.Error}
	}
	return answer.Data, nil
}

// Image loads a picture from the link a screenshot returned. The link is on
// another host, so the key is not sent.
func (c *Client) Image(ctx context.Context, link string) ([]byte, error) {
	target, err := url.Parse(link)
	if err != nil || target.Scheme != "https" && !strings.HasPrefix(link, c.BaseURL) {
		return nil, errors.New("Automatio returned a picture link that is not https")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", c.UserAgent)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not load the picture: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not load the picture: status %d from %s", response.StatusCode, target.Host)
	}
	picture, err := io.ReadAll(io.LimitReader(response.Body, maxImageSize+1))
	if err != nil {
		return nil, fmt.Errorf("could not load the picture: %w", err)
	}
	if len(picture) > maxImageSize {
		return nil, errors.New("the picture is larger than 100 MB")
	}
	if !strings.HasPrefix(http.DetectContentType(picture), "image/") {
		return nil, errors.New("the picture link did not return a picture")
	}
	return picture, nil
}

func (c *Client) call(ctx context.Context, method, path string, body any, repeatable bool) (json.RawMessage, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for try := 1; ; try++ {
		raw, wait, err := c.once(ctx, method, path, payload)
		if err == nil {
			return raw, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		again := repeatable
		var refused *Error
		if errors.As(err, &refused) {
			again = refused.Status == http.StatusTooManyRequests || repeatable && refused.Status >= 500
		}
		if !again || try == maxTries {
			return nil, err
		}
		if wait == 0 {
			wait = time.Duration(try) * 2 * time.Second
		}
		if err := c.Pause(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (c *Client) once(ctx context.Context, method, path string, payload []byte) (json.RawMessage, time.Duration, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Authorization", "Bearer "+c.Key)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", c.UserAgent)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		return nil, 0, fmt.Errorf("could not reach automatio.ai: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, 0, fmt.Errorf("the answer of automatio.ai broke off: %w", err)
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return raw, 0, nil
	}
	return nil, retryAfter(response), refusal(response.StatusCode, raw)
}

func retryAfter(response *http.Response) time.Duration {
	seconds, err := strconv.Atoi(response.Header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(min(seconds, 60)) * time.Second
}

func refusal(status int, raw []byte) error {
	var body struct {
		Error  string `json:"error"`
		Remedy struct {
			Action string `json:"action"`
			URL    string `json:"url"`
		} `json:"remedy"`
		Issues []struct {
			Path    string `json:"path"`
			Message string `json:"message"`
		} `json:"issues"`
	}
	_ = json.Unmarshal(raw, &body)
	if status == http.StatusUnauthorized {
		return &Error{Status: status, Message: "Automatio does not know this API key. Make one at " + KeysURL + " and run `automatio login`."}
	}
	said := body.Error
	if said == "" {
		said = fmt.Sprintf("Automatio answered with status %d.", status)
	}
	for _, issue := range body.Issues {
		if issue.Message != "" && !strings.Contains(said, issue.Message) {
			said = sentence(said) + " " + strings.TrimPrefix(issue.Path+": ", ": ") + issue.Message
		}
	}
	if body.Remedy.Action != "" {
		said = sentence(said) + " " + body.Remedy.Action
	}
	if body.Remedy.URL != "" && !strings.Contains(said, body.Remedy.URL) {
		said = sentence(said) + " " + body.Remedy.URL
	}
	return &Error{Status: status, Message: said}
}

func sentence(text string) string {
	if strings.HasSuffix(text, ".") || strings.HasSuffix(text, "!") || strings.HasSuffix(text, "?") {
		return text
	}
	return text + "."
}
