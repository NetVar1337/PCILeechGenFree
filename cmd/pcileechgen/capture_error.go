package main

// captureCommandError preserves a capture command's exit status and error cause.
type captureCommandError struct {
	cause error
	code  int
}

func (e *captureCommandError) Error() string    { return e.cause.Error() }
func (e *captureCommandError) Unwrap() error    { return e.cause }
func (e *captureCommandError) cliExitCode() int { return e.code }
