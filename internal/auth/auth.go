// Package auth finds and keeps the API key.
package auth

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

// EnvName is the environment variable that wins over a saved key.
const EnvName = "AUTOMATIO_API_KEY"

const (
	service = "automatio-cli"
	account = "api-key"
)

// Where a key was found.
const (
	FromEnv     = "the environment variable " + EnvName
	FromKeyring = "the keyring of this computer"
	FromFile    = "a file only you can read"
)

// ErrNoKey means no key is set anywhere.
var ErrNoKey = errors.New("no API key yet")

// FilePath is where the key goes on a computer without a keyring.
func FilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "automatio", "cli-api-key"), nil
}

// Load returns the key and where it came from.
func Load() (key, source string, err error) {
	if key := strings.TrimSpace(os.Getenv(EnvName)); key != "" {
		return key, FromEnv, nil
	}
	if key, err := ring(func() (string, error) { return keyring.Get(service, account) }); err == nil && key != "" {
		return key, FromKeyring, nil
	}
	path, err := FilePath()
	if err != nil {
		return "", "", ErrNoKey
	}
	saved, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", ErrNoKey
	}
	if err != nil {
		return "", "", err
	}
	if key := strings.TrimSpace(string(saved)); key != "" {
		return key, FromFile, nil
	}
	return "", "", ErrNoKey
}

// Save keeps the key in the keyring, or in a file with mode 600 when the
// computer has no keyring. It returns where the key is now.
func Save(key string) (string, error) {
	_, err := ring(func() (string, error) { return "", keyring.Set(service, account, key) })
	if err == nil {
		return FromKeyring, removeFile()
	}
	path, err := FilePath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	// A new file and a rename, so that an old file with wider rights is not reused.
	file, err := os.CreateTemp(filepath.Dir(path), ".cli-api-key-*") // mode 600
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err := file.WriteString(key + "\n"); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return FromFile + " (" + path + ")", os.Rename(file.Name(), path)
}

// Remove deletes the saved key everywhere this program keeps it.
func Remove() error {
	_, err := ring(func() (string, error) { return "", keyring.Delete(service, account) })
	// Without a keyring there is nothing in it. A keyring that holds a key and
	// refuses to delete it is an error the person must hear about.
	if err != nil {
		if saved, readErr := ring(func() (string, error) { return keyring.Get(service, account) }); readErr == nil && saved != "" {
			return err
		}
	}
	return removeFile()
}

func removeFile() error {
	path, err := FilePath()
	if err != nil {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ring gives up after a few seconds: some Linux keyrings wait forever for a
// window that a terminal session cannot show.
func ring(do func() (string, error)) (string, error) {
	type answer struct {
		value string
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		value, err := do()
		done <- answer{value, err}
	}()
	select {
	case a := <-done:
		return a.value, a.err
	case <-time.After(10 * time.Second):
		return "", errors.New("the keyring did not answer")
	}
}
