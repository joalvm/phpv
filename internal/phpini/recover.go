package phpini

import "context"

// Recover puts back what an interrupted run left, under the lock of the phpv
// folder, for a command that writes and that reads which versions there are
// before it writes. A command that only reads or simulates never calls it.
func (s *Service) Recover(ctx context.Context) error {
	_, err := withLock(ctx, s, func() (struct{}, error) { return struct{}{}, nil })

	return err
}
