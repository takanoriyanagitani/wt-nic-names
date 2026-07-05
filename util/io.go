package util

import "context"

type IO[T any] func(context.Context) (T, error)

type Void struct{}

//nolint:gochecknoglobals
var Empty Void

func Bind[T, U any](
	i IO[T],
	mapper func(T) IO[U],
) IO[U] {
	return func(ctx context.Context) (u U, e error) {
		t, err := i(ctx)
		if nil != err {
			return u, err
		}

		return mapper(t)(ctx)
	}
}
