package main

import (
	"errors"
)

// Bind only a previously enrolled household serial. Never enroll a replacement
// or copy settings from the TV that previously occupied an address.
func reconnectSaved(id, raw string, log logger) error {
	if !rolloutLock.TryLock() {
		return errAuditBusy
	}
	defer rolloutLock.Unlock()
	if !bench.TryLock() {
		return errAuditBusy
	}
	defer bench.Unlock()
	box, err := householdRecord(id)
	if err != nil {
		return err
	}
	var others []BoxRecord
	for _, b := range loadState().Boxes {
		if b.ID != box.ID {
			others = append(others, b)
		}
	}
	addr, err := familyAddress(raw, others)
	if err != nil {
		return err
	}
	a := ADB{path: findADB()}
	if a.path == "" {
		return errors.New("ADB unavailable")
	}
	out, err := adbConnect(a, addr)
	if err != nil || adbConnectFailed(out) {
		return errors.New("check the main wireless debugging address and approve the TV prompt")
	}
	a.target = addr
	if adbDeviceSerial(a) != box.Serial {
		familyDisconnect(a)
		return errors.New("identity not verified; approve debugging on the selected TV and retry")
	}
	done, err := a.sh("settings", "get", "secure", "user_setup_complete")
	if err != nil || done != "1" {
		return errors.New("finish Android setup on the TV first")
	}
	a = preferPersistentADBTarget(a, func(string) {})
	if _, err := familyAddress(a.target, others); err != nil || adbDeviceSerial(a) != box.Serial {
		return errors.New("TV changed during reconnect")
	}
	if _, err := sweepEnabled(a); err != nil {
		return err
	}
	if a.target != box.Address {
		if err := moveSavedTV(box, a.target); err != nil {
			return err
		}
	}
	log("Verified %s. Household profile retained. No apps or accounts changed.", box.Name)
	return nil
}

func moveSavedTV(b BoxRecord, target string) error {
	current, err := householdRecord(b.Address)
	if err != nil || current.Serial != b.Serial || current.ID != b.ID {
		return errors.New("saved TV changed; refresh Fleet")
	}
	if _, found := boxByID(target); found {
		return errors.New("connect address already in use")
	}
	moved := false
	err = editLedger(func(p *planState) error {
		for _, job := range p.Jobs {
			if !terminal(job.Status) {
				return errors.New("finish pending fleet jobs before changing the saved address")
			}
		}
		if err := retargetVerifiedBox(b.Address, target, b.Serial); err != nil {
			return err
		}
		moved = true
		if p.Golden != nil && p.Golden.Reference == b.ID {
			p.Golden.Reference = target
		}
		return nil
	})
	if err != nil && moved {
		if e := retargetVerifiedBox(target, b.Address, b.Serial); e != nil {
			return errors.New("could not restore TV address; review Fleet before deploying")
		}
	}
	return err
}
