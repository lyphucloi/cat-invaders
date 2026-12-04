package game

import "errors"

var (
	ErrInvalidInput = errors.New("invalid player input")
	ErrStaleInput   = errors.New("stale player input")
)

type Input struct {
	Sequence uint32
	MoveX    int8
	MoveY    int8
}

func (i Input) Validate() error {
	if i.MoveX < -1 || i.MoveX > 1 {
		return ErrInvalidInput
	}

	if i.MoveY < -1 || i.MoveY > 1 {
		return ErrInvalidInput
	}

	return nil
}
