package encryption

import "github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"

func Take(p *Policy, text string) (taken bool, err error) {
	k, err := parse(text)
	if err != nil {
		return false, err
	}
	if !p.key.CompareAndSwap(nil, k) {
		return false, nil
	}
	if err := p.store.DeleteState(statekeys.SealRefused); err != nil {
		p.log.Warn("forget the reads of sealed files without the key", "err", err)
	}
	p.log.Info("the daemon took the key of sealed files")
	return true, nil
}
