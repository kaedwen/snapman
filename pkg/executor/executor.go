package executor

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/kaedwen/snapman/pkg/config"
)

// Executor handles pre/post execution commands
type Executor struct {
	asyncProcs map[string]*exec.Cmd
}

// NewExecutor creates a new executor instance
func NewExecutor() *Executor {
	return &Executor{
		asyncProcs: make(map[string]*exec.Cmd),
	}
}

// Execute runs a list of commands sequentially
func (e *Executor) Execute(commands []config.ExecCommand) error {
	for i, cmd := range commands {
		if err := e.executeCommand(cmd, fmt.Sprintf("cmd-%d", i)); err != nil {
			return fmt.Errorf("command %d failed: %w", i, err)
		}
	}
	return nil
}

// executeCommand runs a single command based on its type
func (e *Executor) executeCommand(cmdCfg config.ExecCommand, id string) error {
	var cmd *exec.Cmd

	// Expand environment variables in args
	expandedArgs := make([]string, len(cmdCfg.Args))
	for i, arg := range cmdCfg.Args {
		expandedArgs[i] = os.Expand(arg, func(key string) string {
			// First check command's local env
			if val, ok := cmdCfg.Env[key]; ok {
				return val
			}
			// Fallback to system env
			return os.Getenv(key)
		})
	}

	switch cmdCfg.Type {
	case "shell":
		// For shell commands, expand variables in command string too
		expandedCmd := os.Expand(cmdCfg.Command, func(key string) string {
			if val, ok := cmdCfg.Env[key]; ok {
				return val
			}
			return os.Getenv(key)
		})
		cmd = exec.Command("sh", "-c", expandedCmd)
	case "podman", "docker":
		// For container commands, inject env vars as -e flags
		args := []string{cmdCfg.Command}

		// Add environment variables as -e flags (before other args)
		for key, val := range cmdCfg.Env {
			args = append(args, "-e", fmt.Sprintf("%s=%s", key, val))
		}

		// Add remaining args (already expanded)
		args = append(args, expandedArgs...)
		cmd = exec.Command(cmdCfg.Type, args...)
	default:
		return fmt.Errorf("unknown command type: %s", cmdCfg.Type)
	}

	// Set environment variables for the snapman process itself
	// (this affects shell commands and the podman/docker process)
	if len(cmdCfg.Env) > 0 {
		cmd.Env = os.Environ()
		for key, val := range cmdCfg.Env {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", key, val))
		}
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if cmdCfg.Async {
		// Start async and store for later cleanup
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to start async command: %w", err)
		}
		e.asyncProcs[id] = cmd
		return nil
	}

	// Synchronous execution
	return cmd.Run()
}

// KillAsync terminates an async command by ID
func (e *Executor) KillAsync(id string) error {
	cmd, exists := e.asyncProcs[id]
	if !exists {
		return nil // Already finished or never started
	}

	if cmd.Process != nil {
		if err := cmd.Process.Kill(); err != nil {
			return fmt.Errorf("failed to kill process: %w", err)
		}
	}

	delete(e.asyncProcs, id)
	return nil
}

// Cleanup kills all remaining async processes
func (e *Executor) Cleanup() {
	for id := range e.asyncProcs {
		_ = e.KillAsync(id)
	}
}
