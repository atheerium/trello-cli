package cli

import (
	"errors"
	"fmt"
)

const (
	exitOK        = 0
	exitUsage     = 1
	exitNotFound  = 2
	exitAuth      = 3
	exitRateLimit = 4
	exitUpstream  = 5
	exitAmbiguous = 6
	exitInvalid   = 7
	exitInternal  = 8
	exitPrecond   = 9
)

type CodedError struct {
	Code    string
	Message string
	Hint    string
	Exit    int
	Details map[string]any
}

func (e *CodedError) Error() string { return e.Message }

func usageErr(msg, hint string) *CodedError {
	return &CodedError{Code: "usage", Message: msg, Hint: hint, Exit: exitUsage}
}

func notFoundErr(msg, hint string) *CodedError {
	return &CodedError{Code: "not_found", Message: msg, Hint: hint, Exit: exitNotFound}
}

func authErr(msg, hint string) *CodedError {
	return &CodedError{Code: "auth_missing", Message: msg, Hint: hint, Exit: exitAuth}
}

func ambiguousErr(msg string, candidates []map[string]any) *CodedError {
	return &CodedError{
		Code:    "ambiguous",
		Message: msg,
		Hint:    "pass the id from candidates, or a longer, unique name",
		Exit:    exitAmbiguous,
		Details: map[string]any{"candidates": candidates},
	}
}

func preconditionErr(msg, hint string) *CodedError {
	return &CodedError{Code: "precondition", Message: msg, Hint: hint, Exit: exitPrecond}
}

func toCodedError(err error) *CodedError {
	if ce, ok := err.(*CodedError); ok {
		return ce
	}
	var ue *usageError
	if errors.As(err, &ue) {
		return &CodedError{Code: "usage", Message: ue.msg, Hint: ue.hint, Exit: exitUsage}
	}
	return &CodedError{Code: "internal", Message: fmt.Sprint(err), Exit: exitInternal}
}
