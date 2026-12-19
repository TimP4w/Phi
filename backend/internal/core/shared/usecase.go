package shared

import "context"

type UseCase[I any, O any] interface {
	Execute(context.Context, I) (O, error)
}
