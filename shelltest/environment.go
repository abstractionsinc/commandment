package shelltest

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	// windowsOS is the Go runtime GOOS spelling used where a platform branch is
	// expressed in shared source.
	windowsOS                = "windows"
	frameworkHomeDirectory   = "home"
	frameworkConfigDirectory = "xdg-config"
	frameworkCacheDirectory  = "xdg-cache"
	frameworkDataDirectory   = "xdg-data"
	frameworkStateDirectory  = "xdg-state"
	frameworkZdotDirectory   = "zdotdir"
	frameworkInputFile       = "inputrc"
	frameworkHistoryFile     = "history"
	frameworkStartupFile     = "empty-startup"
)

// prepareFrameworkEnvironment owns fixed startup paths through the same
// contained filesystem primitives as setup files. The probe and shell each
// receive empty startup files, but neither pass truncates an existing object.
func prepareFrameworkEnvironment(workspace string) error {
	for _, directory := range []string{frameworkHomeDirectory, frameworkConfigDirectory, frameworkCacheDirectory, frameworkDataDirectory, frameworkStateDirectory, frameworkZdotDirectory} {
		if err := ensureWorkspaceDirectory(workspace, directory); err != nil {
			failure := workspaceError{
				operation: createShellDirectory,
				path:      directory,
				cause:     err,
			}
			return failure
		}
	}
	for _, file := range []string{frameworkInputFile, frameworkHistoryFile, frameworkStartupFile} {
		if err := replaceWorkspaceFile(workspace, file); err != nil {
			failure := workspaceError{
				operation: createShellStartupFile,
				path:      file,
				cause:     err,
			}
			return failure
		}
	}
	return nil
}

func frameworkEnvironment(workspace string) []string {
	home := filepath.Join(workspace, frameworkHomeDirectory)
	config := filepath.Join(workspace, frameworkConfigDirectory)
	cache := filepath.Join(workspace, frameworkCacheDirectory)
	data := filepath.Join(workspace, frameworkDataDirectory)
	state := filepath.Join(workspace, frameworkStateDirectory)
	zdotdir := filepath.Join(workspace, frameworkZdotDirectory)
	inputrc := filepath.Join(workspace, frameworkInputFile)
	histfile := filepath.Join(workspace, frameworkHistoryFile)
	emptyStartup := filepath.Join(workspace, frameworkStartupFile)

	environment := os.Environ()
	base := make([]string, 0, len(environment))
	for _, entry := range environment {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if name == "" {
			continue
		}
		if strings.HasPrefix(name, "BASH_FUNC_") {
			continue
		}
		switch environmentKey(name) {
		case "ENV", "BASH_ENV", "HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "ZDOTDIR", "INPUTRC", "HISTFILE", "PROMPT_COMMAND", "PS1", "PS2", "PS3", "PS4":
			continue
		}
		base = append(base, entry)
	}

	overrides := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + config,
		"XDG_CACHE_HOME=" + cache,
		"XDG_DATA_HOME=" + data,
		"XDG_STATE_HOME=" + state,
		"ZDOTDIR=" + zdotdir,
		"INPUTRC=" + inputrc,
		"HISTFILE=" + histfile,
		"ENV=" + emptyStartup,
		"BASH_ENV=" + emptyStartup,
		"TERM=xterm-256color",
	}
	if runtime.GOOS == windowsOS {
		overrides = append(overrides, "USERPROFILE="+home, "APPDATA="+config, "LOCALAPPDATA="+data)
	}
	return overlayEnvironment(base, overrides...)
}

func shellEnvironment(workspace string, plan setupPlan) ([]string, error) {
	if err := prepareFrameworkEnvironment(workspace); err != nil {
		return nil, err
	}
	base := frameworkEnvironment(workspace)
	pathValue, _ := environmentValue(base, "PATH")
	pathKey := environmentKey("PATH")
	overrides := make([]string, len(plan.environment)+1)
	for index, entry := range plan.environment {
		overrides[index] = entry.name + "=" + entry.value
		key := environmentKey(entry.name)
		if key == pathKey {
			pathValue = entry.value
		}
	}
	pathEntry := filepath.Join(workspace, helperDirectory)
	if pathValue != "" {
		pathEntry += string(os.PathListSeparator) + pathValue
	}
	overrides[len(plan.environment)] = "PATH=" + pathEntry
	environment := overlayEnvironment(base, overrides...)
	return environment, nil
}

func overlayEnvironment(base []string, overrides ...string) []string {
	values := make(map[string]string, len(base)+len(overrides))
	order := make([]string, 0, len(base)+len(overrides))
	add := func(entry string) {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			return
		}
		if name == "" {
			return
		}
		key := environmentKey(name)
		if _, exists := values[key]; !exists {
			order = append(order, key)
		}
		values[key] = entry
	}
	for _, entry := range base {
		add(entry)
	}
	for _, entry := range overrides {
		add(entry)
	}
	result := make([]string, len(order))
	for index, key := range order {
		result[index] = values[key]
	}
	return result
}

func removeEnvironment(environment []string, name string) []string {
	key := environmentKey(name)
	remove := func(entry string) bool {
		entryName, _, ok := strings.Cut(entry, "=")
		if !ok {
			return false
		}
		entryKey := environmentKey(entryName)
		return entryKey == key
	}
	return slices.DeleteFunc(environment, remove)
}

func environmentValue(environment []string, name string) (string, bool) {
	key := environmentKey(name)
	for _, e := range slices.Backward(environment) {
		entryName, value, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		entryKey := environmentKey(entryName)
		if entryKey == key {
			return value, true
		}
	}
	return "", false
}

func validEnvironmentName(name string) bool {
	if name == "" {
		return false
	}
	return !strings.ContainsAny(name, "=\x00")
}

func environmentKey(name string) string {
	if runtime.GOOS == windowsOS {
		return strings.ToUpper(name)
	}
	return name
}
