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
	shutdown, err := InitTracing(ctx)
	if err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	defer func() { _ = shutdown(context.Background()) }()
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

// RoleFunc adapts a function into a Role. It is useful for existing providers
// that already own their setup and only need common supervision.
type RoleFunc struct {
	RoleName string
	RunFunc  func(context.Context) error
}

func (r RoleFunc) Name() string { return r.RoleName }
func (r RoleFunc) Run(ctx context.Context) error {
	return r.RunFunc(ctx)
}
