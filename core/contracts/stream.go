package contracts

import "context"

type TokenStreamFunc func(delta string)

type tokenStreamKey struct{}

func WithTokenStream(ctx context.Context, fn TokenStreamFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, tokenStreamKey{}, fn)
}

func TokenStreamFrom(ctx context.Context) TokenStreamFunc {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(tokenStreamKey{}).(TokenStreamFunc)
	return fn
}
