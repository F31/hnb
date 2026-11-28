package providerruntime

import (
	"context"
	"errors"
	"fmt"
)

// Role is one independently supervised provider role.
type Role interface {
	Name() string
	Run(ctx context.Context) error
}

// RunRoles starts every role and fails closed when any role fails. It returns
// when the context is cancelled or a role returns an error.
func RunRoles(ctx context.Context, roles ...Role) error {
	if len(roles) == 0 {
		return errors.New("at least one provider role is required")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, len(roles))
	for _, role := range roles {
		role := role
		go func() {
			if err := role.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				errs <- fmt.Errorf("%s: %w", role.Name(), err)
				return
			}
			errs <- nil
		}()
	}
	for range roles {
		if err := <-errs; err != nil {
			return err
		}
	}
	return nil
}
