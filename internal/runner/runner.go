package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"time"
)

// ErrBusy is returned when a CLI task is already in progress.
var ErrBusy = errors.New("a CLI task is already running")

const maxOutputBytes = 2 * 1024 * 1024 // 2 MiB safety cap

// Result contains the sanitized outcome of a single CLI invocation.
type Result struct {
	Output    string
	ExitCode  int
	Cancelled bool
	TimedOut  bool
	Truncated bool
	Duration  time.Duration
}

// Status reports the current state of the runner.
type Status struct {
	Running   bool
	Elapsed   time.Duration
	TurnCount int
}

// Runner invokes an unmodified local CLI binary one task at a time inside a locked directory.
type Runner struct {
	command      string
	baseArgs     []string
	continueFlag string
	workspaceDir string
	timeout      time.Duration

	mu         sync.Mutex
	running    bool
	cancelFn   context.CancelFunc
	startedAt  time.Time
	hasSession bool
	turnCount  int
}

// New creates a Runner bound to a fixed CLI command, base arguments, and isolated working directory.
func New(command string, baseArgs []string, workspaceDir string, timeout time.Duration) *Runner {
	return &Runner{
		command:      command,
		baseArgs:     slices.Clone(baseArgs),
		continueFlag: "-c",
		workspaceDir: workspaceDir,
		timeout:      timeout,
	}
}

// WorkspaceDir returns the locked working directory for all CLI invocations.
func (r *Runner) WorkspaceDir() string {
	return r.workspaceDir
}

// CommandSummary returns a human-readable representation of the configured CLI command.
func (r *Runner) CommandSummary() string {
	if len(r.baseArgs) == 0 {
		return r.command
	}
	return fmt.Sprintf("%s %v", r.command, r.baseArgs)
}

func (r *Runner) buildArgs(useContinue bool, prompt string) []string {
	args := make([]string, 0, len(r.baseArgs)+2)
	if useContinue && r.continueFlag != "" {
		args = append(args, r.continueFlag)
	}
	args = append(args, r.baseArgs...)
	args = append(args, prompt)
	return args
}

// Status returns whether a task is currently running and the active conversation turn count.
func (r *Runner) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		return Status{Running: false, TurnCount: r.turnCount}
	}
	return Status{
		Running:   true,
		Elapsed:   time.Since(r.startedAt),
		TurnCount: r.turnCount,
	}
}

// ResetSession clears the multi-turn conversation state so the next prompt starts a fresh session.
// Returns ErrBusy if a task is currently running.
func (r *Runner) ResetSession() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return ErrBusy
	}
	r.hasSession = false
	r.turnCount = 0
	return nil
}

// Cancel terminates the currently running CLI task, if any.
// Returns true if an active task was signalled to stop.
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running || r.cancelFn == nil {
		return false
	}
	r.cancelFn()
	return true
}

// Run executes the configured CLI command with the user's prompt.
// Only one task may run at a time; concurrent calls fail immediately with ErrBusy.
func (r *Runner) Run(parentCtx context.Context, prompt string) (Result, error) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return Result{}, ErrBusy
	}

	taskCtx, cancel := context.WithTimeout(parentCtx, r.timeout)
	r.running = true
	r.cancelFn = cancel
	r.startedAt = time.Now()
	startTime := r.startedAt
	useContinue := r.hasSession && r.continueFlag != ""
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		r.running = false
		r.cancelFn = nil
		r.mu.Unlock()
		cancel()
	}()

	args := r.buildArgs(useContinue, prompt)
	cmd := exec.Command(r.command, args...)
	// Strictly lock working directory to the configured isolated workspace.
	cmd.Dir = r.workspaceDir
	configureProcess(cmd)

	outBuf := &limitedBuffer{limit: maxOutputBytes}
	cmd.Stdout = outBuf
	cmd.Stderr = outBuf

	if err := cmd.Start(); err != nil {
		return Result{Duration: time.Since(startTime)}, fmt.Errorf("start %q: %w", r.command, err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	var cancelled, timedOut bool

	select {
	case waitErr = <-waitCh:
	case <-taskCtx.Done():
		if errors.Is(taskCtx.Err(), context.DeadlineExceeded) {
			timedOut = true
		} else {
			cancelled = true
		}
		killProcessTree(cmd)
		waitErr = <-waitCh
	}

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else if !cancelled && !timedOut {
			return Result{
				Output:    StripANSI(outBuf.String()),
				Truncated: outBuf.truncated,
				Duration:  time.Since(startTime),
			}, waitErr
		}
	}

	if !cancelled && !timedOut && exitCode == 0 {
		r.mu.Lock()
		r.hasSession = true
		r.turnCount++
		r.mu.Unlock()
	}

	return Result{
		Output:    StripANSI(outBuf.String()),
		ExitCode:  exitCode,
		Cancelled: cancelled,
		TimedOut:  timedOut,
		Truncated: outBuf.truncated,
		Duration:  time.Since(startTime),
	}, nil
}

// limitedBuffer is a thread-safe bytes.Buffer that caps total stored bytes.
type limitedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	origLen := len(p)
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		b.truncated = true
		return origLen, nil
	}
	if len(p) > remaining {
		b.buf.Write(p[:remaining])
		b.truncated = true
		return origLen, nil
	}
	b.buf.Write(p)
	return origLen, nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
