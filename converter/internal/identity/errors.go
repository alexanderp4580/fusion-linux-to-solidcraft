// Package identity matches recorded Fusion geometry to built SolidCraft geometry. It fails on zero or two candidates.
package identity

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrNoMatch   = errors.New("no built candidate matches the recorded geometry")
	ErrAmbiguous = errors.New("more than one built candidate matches the recorded geometry")
)

// NoMatchError says what was looked for and which candidate came closest.
type NoMatchError struct {
	Kind     string
	Recorded string
	Nearest  string
	Distance float64
}

func (e *NoMatchError) Error() string {
	msg := fmt.Sprintf("no %s matches %s", e.Kind, e.Recorded)
	if e.Nearest != "" {
		msg += fmt.Sprintf("; nearest is %s (difference %.6g)", e.Nearest, e.Distance)
	}
	return msg
}

func (e *NoMatchError) Unwrap() error { return ErrNoMatch }

// AmbiguityError lists the candidates that all fit one recorded item.
type AmbiguityError struct {
	Kind       string
	Recorded   string
	Candidates []string
}

func (e *AmbiguityError) Error() string {
	return fmt.Sprintf("%d %s candidates match %s: %s", len(e.Candidates), e.Kind, e.Recorded, strings.Join(e.Candidates, ", "))
}

func (e *AmbiguityError) Unwrap() error { return ErrAmbiguous }
