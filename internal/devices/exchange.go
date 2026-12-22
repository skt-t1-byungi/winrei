package devices

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	bootstrap "github.com/skt-t1-byungi/winrei/internal/transport/enroll"
)

// exchangePC runs one attempt on the fixed enrollment port. Nothing here
// retries: a repeated attempt needs the user to submit a code again.
func exchangePC(ctx context.Context, address, code, macID string, publicKey []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
	c, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(address, "49731"))
	if err != nil {
		if ctx.Err() != nil {
			return verifiedPC{}, ctx.Err()
		}
		return verifiedPC{}, ErrOffline
	}
	return exchangeOver(ctx, c, code, macID, publicKey, known)
}

func exchangeOver(ctx context.Context, c net.Conn, code, macID string, publicKey []byte, known func(verifiedPC, string) error) (verifiedPC, error) {
	pc, check, err := bootstrap.Client(ctx, c, code, bootstrap.Mac{MacID: macID, Name: macName(macID), ClientKey: publicKey})
	if err != nil {
		if ctx.Err() != nil {
			return verifiedPC{}, ctx.Err()
		}
		if errors.Is(err, bootstrap.ErrSilent) {
			return verifiedPC{}, ErrOffline
		}
		// A wrong code and a closed prompt look the same from here.
		return verifiedPC{}, ErrCode
	}
	peer := verifiedPC{id: pc.DeviceID, name: pc.Name, arch: pc.Arch, user: pc.User, hostKey: pc.HostKey}
	if err := known(peer, check); err != nil {
		c.Close() // invalidates the Windows prompt
		return verifiedPC{}, err
	}
	// Windows may have saved a grant from this point on, whatever arrives.
	// A lost marker still permits the caller's single pinned check.
	if err := bootstrap.Wait(ctx, c); err != nil && !errors.Is(err, bootstrap.ErrLostCompletion) {
		return verifiedPC{}, errors.Join(err, ErrUntracked)
	}
	return peer, nil
}

// macName crosses the network before the exchange authenticates anyone.
// Use part of the random local ID, never the computer or account name.
func macName(macID string) string { return fmt.Sprintf("Mac %.4s", macID) }
