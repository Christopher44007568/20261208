package graph

import "fmt"

type graphError struct{ msg string }

func (e *graphError) Error() string { return e.msg }

func errf(format string, args ...any) error {
	return &graphError{msg: fmt.Sprintf(format, args...)}
}
