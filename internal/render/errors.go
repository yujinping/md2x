package render

import "errors"

// Error codes shared by the CLI JSON payloads. Keep them stable: hosts switch on
// these strings instead of parsing messages.
const (
	CodeUsage          = "usage"
	CodeInput          = "input"
	CodeRender         = "render"
	CodeConfig         = "config"
	CodeRootEscape     = "root_escape"
	CodeOutputTooLarge = "output_too_large"
	CodeDependencyMiss = "dependency_missing"
	CodeUnsupported    = "unsupported"
)

// Error is a render failure with a stable machine-readable code.
type Error struct {
	Code    string
	Message string
	Details map[string]string
}

func (e *Error) Error() string { return e.Message }

// NewError builds a coded error.
func NewError(code, message string, details map[string]string) *Error {
	return &Error{Code: code, Message: message, Details: details}
}

// ErrorInfo extracts the code and details from err when it is a coded render
// error. Unknown errors return an empty code.
func ErrorInfo(err error) (string, map[string]string) {
	var re *Error
	if errors.As(err, &re) {
		return re.Code, re.Details
	}
	return "", nil
}
