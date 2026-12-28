package host

// The panel has no approval any more, and the service refuses both actions.
// Earlier tests still send them, as an old or forged helper could.
func (p *Panel) DecidePairing(ticket string, yes bool) error {
	action := "reject"
	if yes {
		action = "accept"
	}
	_, err := p.call(panelRequest{Action: action, Ticket: ticket})
	return err
}
