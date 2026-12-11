package sqlite

import "context"

// ExecForTest runs a statement in the context's transaction.
func ExecForTest(ctx context.Context, query string, args ...any) error {
	_, err := dbWrapper.Exec(ctx, query, args...)
	return err
}

// GetForTest reads one value in the context's transaction.
func GetForTest(ctx context.Context, dest any, query string, args ...any) error {
	return dbWrapper.Get(ctx, dest, query, args...)
}
