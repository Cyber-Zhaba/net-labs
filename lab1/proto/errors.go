package proto

import "fmt"

type Error struct { Msg string }

func (e *Error) Error() string { retun e.Msg }

func Errorf(format string, a ...any) error {
	return &Error{Msg: fmt.Sprintf(format,, a...)}
}
