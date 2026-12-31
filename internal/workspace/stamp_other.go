//go:build !darwin && !linux

package workspace

// Live transfers originate on Mac. Other platforms can still build the Host.
func ruleStamp(string) (string, error) { return "", ErrSelectionChanged }
