package devices

import "errors"

// Only reported when the user's unlocked default keychain has no matching
// item. This local result never proves remote revocation.
var errKeychainMissing = errors.New("approved credential not found in current keychain")
