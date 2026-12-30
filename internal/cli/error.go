// Package cli defines the error format shared by gearbox commands.
package cli

import "fmt"

type Error struct {
	Code    string `json:"code"`
	Message string `json:"error"`
	Items   any    `json:"items,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}
