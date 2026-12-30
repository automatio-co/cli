package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// note writes a line for the person, never into the result.
func (a *app) note(format string, args ...any) { _, _ = fmt.Fprintf(a.err, format+"\n", args...) }

// info is a note that --quiet leaves out.
func (a *app) info(format string, args ...any) {
	if !a.quiet {
		a.note(format, args...)
	}
}

// print writes the result.
func (a *app) print(text string) error {
	text = strings.TrimRight(clean(text), "\n")
	_, err := fmt.Fprintln(a.out, text)
	return err
}

func (a *app) printJSON(raw json.RawMessage) error {
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return err
	}
	_, err := fmt.Fprintln(a.out, clean(out.String()))
	return err
}

// clean removes control characters. The text comes from an AI and from web
// pages, and an escape sequence in it could rewrite what the terminal shows.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, text)
}

// line is clean text on one line.
func line(text string) string { return strings.Join(strings.Fields(clean(text)), " ") }

// save writes a file in one step, so that a failure leaves no half file.
func save(path string, content []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".automatio-*")
	if err != nil {
		var where *os.PathError
		if errors.As(err, &where) {
			err = where.Err
		}
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err := io.Copy(file, bytes.NewReader(content)); err != nil {
		_ = file.Close()
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	mode := os.FileMode(0o644)
	if old, err := os.Stat(path); err == nil {
		mode = old.Mode().Perm()
	}
	if err := os.Chmod(file.Name(), mode); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	return nil
}

func duration(d time.Duration) string { return d.Round(time.Second).String() }

func credits(n float64) string {
	unit := " credits"
	if n == 1 {
		unit = " credit"
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", n), "0"), ".") + unit
}
