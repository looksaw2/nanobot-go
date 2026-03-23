// Package tools provides built-in tool implementations.
package tools

import (
	"bytes"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ExecTool executes shell commands.
type ExecTool struct {
	WorkingDir          string
	Timeout             int
	RestrictToWorkspace bool
	PathAppend          string
}

func (t *ExecTool) Name() string { return "exec" }

func (t *ExecTool) Description() string {
	return "Execute a shell command and return the output. Use for running scripts, system commands, git operations, etc."
}

func (t *ExecTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"command": map[string]interface{}{
				"type":        "string",
				"description": "The shell command to execute.",
			},
			"working_dir": map[string]interface{}{
				"type":        "string",
				"description": "Optional working directory (default: workspace).",
			},
			"timeout": map[string]interface{}{
				"type":        "integer",
				"description": "Timeout in seconds (default: configured timeout).",
			},
		},
		"required": []string{"command"},
	}
}

func (t *ExecTool) Execute(args map[string]interface{}) (string, error) {
	command, _ := args["command"].(string)
	if command == "" {
		return "", fmt.Errorf("command is required")
	}

	workingDir := t.WorkingDir
	if wd, ok := args["working_dir"].(string); ok && wd != "" {
		workingDir = wd
	}

	timeout := time.Duration(t.Timeout) * time.Second
	if to, ok := args["timeout"].(float64); ok && to > 0 {
		timeout = time.Duration(to) * time.Second
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("bash", "-c", command)
	}

	if workingDir != "" {
		cmd.Dir = workingDir
	}

	// Set PATH if needed
	if t.PathAppend != "" {
		env := cmd.Environ()
		for i, e := range env {
			if strings.HasPrefix(e, "PATH=") {
				env[i] = e + ":" + t.PathAppend
				break
			}
		}
		cmd.Env = env
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Run with timeout
	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	select {
	case err := <-done:
		out := stdout.String()
		errOut := stderr.String()
		result := ""
		if out != "" {
			result += out
		}
		if errOut != "" {
			if result != "" {
				result += "\n"
			}
			result += "STDERR:\n" + errOut
		}
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				result += fmt.Sprintf("\nExit code: %d", exitErr.ExitCode())
			} else {
				result += fmt.Sprintf("\nError: %v", err)
			}
		}
		if result == "" {
			result = "(no output)"
		}
		return result, nil

	case <-time.After(timeout):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return fmt.Sprintf("Command timed out after %v", timeout), nil
	}
}
