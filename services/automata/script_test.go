package automata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/barnybug/gohome/config"
	"github.com/barnybug/gohome/services"
)

func writeEchoScript(t *testing.T) string {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "echo.sh"), []byte("#!/bin/sh\necho \"$@\"\n"), 0755)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return dir
}

func TestScriptRuns(t *testing.T) {
	t.Setenv(ScriptsEnv, writeEchoScript(t))
	out, err := script("echo.sh light.kitchen on -1.5 12:30")
	assert.NoError(t, err)
	assert.Equal(t, "light.kitchen on -1.5 12:30\n", out)
}

func TestScriptCollapsesSpaces(t *testing.T) {
	t.Setenv(ScriptsEnv, writeEchoScript(t))
	out, err := script("  echo.sh   a  b ")
	assert.NoError(t, err)
	assert.Equal(t, "a b\n", out)
}

func TestScriptDisabledWithoutEnv(t *testing.T) {
	t.Setenv(ScriptsEnv, "")
	// the old config setting must have no effect
	services.Config = &config.Config{}
	services.Config.General.Scripts = "/bin"
	_, err := script("sh -c id")
	assert.Equal(t, errScriptsDisabled, err)
}

func TestScriptDisabledWithRelativeDir(t *testing.T) {
	t.Setenv(ScriptsEnv, "scripts")
	_, err := script("sh -c id")
	assert.Equal(t, errScriptsDisabled, err)
}

func TestScriptRejectsNames(t *testing.T) {
	t.Setenv(ScriptsEnv, writeEchoScript(t))
	for _, name := range []string{"../echo.sh", "/bin/sh", "sub/echo.sh", ".", "..", ".hidden", "-x", "a$b"} {
		_, err := script(name)
		assert.Error(t, err, name)
	}
	_, err := script("")
	assert.Error(t, err)
}

func TestScriptRejectsArgs(t *testing.T) {
	t.Setenv(ScriptsEnv, writeEchoScript(t))
	for _, arg := range []string{"-c", "--output", "-", "$(id)", "`id`", "a;b", "a|b", "a&b", "a>b", "../etc", "/etc/passwd", "~", "*", "'", "\""} {
		_, err := script("echo.sh " + arg)
		assert.Error(t, err, arg)
	}
}

func TestScriptRejectsTooManyArgs(t *testing.T) {
	t.Setenv(ScriptsEnv, writeEchoScript(t))
	_, err := script("echo.sh a b c d e f g h i j k l m n o p q")
	assert.Error(t, err)
}
