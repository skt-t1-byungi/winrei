package access

import "context"

// The panel has no approval any more: a verified Mac gets its grant while
// GrantWhile lives. The tests that were written for the click still hold the
// same checks from outside, one step at a time, so they keep it here.
func (c *Consent) Decide(ticket string, approve bool) (Principal, error) {
	return c.DecideContext(context.Background(), ticket, approve)
}

func (c *Consent) DecideContext(ctx context.Context, ticket string, approve bool) (Principal, error) {
	if !c.Supported() {
		return Principal{}, ErrUnsupported
	}
	who, err := c.pair.decide(ctx, ticket, approve)
	if err != nil {
		return Principal{}, ErrDenied
	}
	return who, nil
}
