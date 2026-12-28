package service

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// The launcher and the helper must ask who owns the pipe, not only which
// process serves it. Everything else about this pipe is right.
func TestDialChecksPipeOwner(t *testing.T) {
	owner, session := syntheticSession(t)
	self, err := pinProcess(windows.CurrentProcess())
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	other, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	read := ownerOf
	defer func() { ownerOf = read }()
	for name, answer := range map[string]func(windows.Handle) (*windows.SID, error){
		"same":       read,
		"other":      func(windows.Handle) (*windows.SID, error) { return other, nil },
		"unreadable": func(windows.Handle) (*windows.SID, error) { return owner, errors.New("denied") },
		"none":       func(windows.Handle) (*windows.SID, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			listener, err := listen(owner, owner, session)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ownerOf = answer
			for _, open := range []func() error{
				func() error {
					c, err := dial(t.Context(), listener.Name(), self, owner, session)
					if err == nil {
						c.Close()
					}
					return err
				},
			} {
				if err := open(); (err == nil) != (name == "same") {
					t.Fatal("pipe owner", err)
				}
			}
		})
	}
}
