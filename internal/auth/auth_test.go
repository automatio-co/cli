package auth

import (
	"errors"
	"os"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, dir)
	}
	t.Setenv(EnvName, "")
}

func TestWithoutAKeyringTheKeyGoesToAPrivateFile(t *testing.T) {
	isolate(t)
	keyring.MockInitWithError(errors.New("no keyring here"))
	if _, err := Save("aut_FAKE_one"); err != nil {
		t.Fatal(err)
	}
	path, _ := FilePath()
	// A second save must not keep rights somebody widened.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Save("aut_FAKE_two"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
	if key, source, err := Load(); key != "aut_FAKE_two" || source != FromFile || err != nil {
		t.Errorf("load = %q, %q, %v", key, source, err)
	}
	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(); !errors.Is(err, ErrNoKey) {
		t.Errorf("after remove: %v", err)
	}
	if err := Remove(); err != nil {
		t.Errorf("a second remove: %v", err)
	}
}

func TestTheEnvironmentWins(t *testing.T) {
	isolate(t)
	keyring.MockInit()
	if _, err := Save("aut_FAKE_saved"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvName, " aut_FAKE_env\n")
	if key, source, _ := Load(); key != "aut_FAKE_env" || source != FromEnv {
		t.Errorf("load = %q, %q", key, source)
	}
}
