package automata

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/barnybug/gohome/util"
)

// ScriptsEnv names the environment variable holding the directory of scripts
// that the `script` query and the Script() action may run. It is read from the
// local environment, never from the config topic, so that nobody who can
// publish config can choose which programs run.
const ScriptsEnv = "GOHOME_SCRIPTS"

const maxScriptArgs = 16

// Script names are plain file names in the scripts directory.
var reScriptName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Arguments are plain words: no shell metacharacters, no path separators, and
// no leading '-' (so they cannot be read as options), except negative numbers.
var reScriptArg = regexp.MustCompile(`^(?:[A-Za-z0-9_.,:=@+][A-Za-z0-9_.,:=@+-]*|-[0-9][0-9.]*)$`)

var errScriptsDisabled = fmt.Errorf("running scripts is disabled: set %s to an absolute directory", ScriptsEnv)

// scriptsDir returns the scripts directory from the environment. It fails
// closed: an unset or relative directory disables running scripts.
func scriptsDir() (string, error) {
	dir := util.ExpandUser(os.Getenv(ScriptsEnv))
	if dir == "" || !filepath.IsAbs(dir) {
		return "", errScriptsDisabled
	}
	return filepath.Clean(dir), nil
}

// scriptCommand validates a "name arg..." command line and returns the path of
// the script and its arguments.
func scriptCommand(command string) (string, []string, error) {
	dir, err := scriptsDir()
	if err != nil {
		return "", nil, err
	}
	words := strings.Fields(command)
	if len(words) == 0 {
		return "", nil, errors.New("expected a script name argument")
	}
	name, args := words[0], words[1:]
	if !reScriptName.MatchString(name) {
		return "", nil, fmt.Errorf("invalid script name %q", name)
	}
	if len(args) > maxScriptArgs {
		return "", nil, fmt.Errorf("too many arguments (maximum %d)", maxScriptArgs)
	}
	for _, arg := range args {
		if !reScriptArg.MatchString(arg) {
			return "", nil, fmt.Errorf("invalid argument %q", arg)
		}
	}
	return filepath.Join(dir, name), args, nil
}

func script(command string) (string, error) {
	cmd, args, err := scriptCommand(command)
	if err != nil {
		return "", err
	}
	log.Println("Running script:", cmd, args)
	output, err := exec.Command(cmd, args...).CombinedOutput()
	return string(output), err
}

func asyncScript(command string) {
	// run non-blocking
	go func() {
		output, err := script(command)
		output = strings.TrimSpace(output)
		if err != nil {
			log.Printf("Script '%s' failed: %s\n%s", command, err, output)
			return
		}
		log.Printf("Script '%s' successful: %s", command, output)
	}()
}
