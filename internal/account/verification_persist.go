package account

import (
	"encoding/json"
	"errors"
	"time"
)

const verificationKeyring = "https://hoyo-center.local/accounts/verification-proof"

// persistedProofLifetime bounds a restored proof within one process run. The
// official service decides actual validity and rejects a stale proof with the
// 1034 gate, so the next official request simply re-verifies.
const persistedProofLifetime = 24 * time.Hour

// verificationProofEntry persists a completed proof in the system keyring. The
// scope travels with the proof so reuse stays bound to one record
// service/account/role, exactly like the in-memory proof.
type verificationProofEntry struct {
	Challenge string `json:"challenge"`
	Service   string `json:"service"`
	Cookie    string `json:"cookie"`
	Biz       string `json:"biz"`
	Region    string `json:"region"`
	UID       string `json:"uid"`
}

func (entry verificationProofEntry) scope() verificationScope {
	return verificationScope{service: entry.Service, cookie: entry.Cookie, biz: entry.Biz, region: entry.Region, uid: entry.UID}
}

func (v *Vault) loadVerificationProof() (verificationProofEntry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return verificationProofEntry{}, ErrKeyring
	}
	raw, err := v.store.Get(verificationKeyring, KeyringAccount)
	if errors.Is(err, ErrNotFound) {
		return verificationProofEntry{}, ErrNotFound
	}
	if err != nil {
		return verificationProofEntry{}, ErrKeyring
	}
	var entry verificationProofEntry
	if decode(raw, &entry) != nil || entry.Challenge == "" {
		return verificationProofEntry{}, ErrNotFound
	}
	return entry, nil
}

func (v *Vault) saveVerificationProof(entry verificationProofEntry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return ErrKeyring
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return ErrCredentials
	}
	if v.store.Set(verificationKeyring, KeyringAccount, raw) != nil {
		return ErrKeyring
	}
	return nil
}

// ForgetVerification deletes the persisted proof, e.g. when the account is forgotten.
func (v *Vault) ForgetVerification() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return ErrKeyring
	}
	if err := v.store.Delete(verificationKeyring, KeyringAccount); err != nil && !errors.Is(err, ErrNotFound) {
		return ErrKeyring
	}
	return nil
}

// SaveVerificationProof persists a completed proof to the system keyring so the
// next official request can reuse it after a restart. Best effort: a keyring
// failure never fails the verification itself, and the in-memory proof stays
// usable for the current run.
func (c *Client) SaveVerificationProof(proof verificationProof) error {
	if c.recordVault == nil || proof.challenge == "" || proof.request == nil {
		return nil
	}
	entry := verificationProofEntry{
		Challenge: proof.challenge,
		Service:   proof.request.scope.service,
		Cookie:    proof.request.scope.cookie,
		Biz:       proof.request.scope.biz,
		Region:    proof.request.scope.region,
		UID:       proof.request.scope.uid,
	}
	c.proofMu.Lock()
	c.proofEntry = entry
	c.proofLoaded = true
	c.proofMu.Unlock()
	return c.recordVault.saveVerificationProof(entry)
}

// persistedVerification returns the keyring-persisted proof for scope when one
// exists. The official service decides validity; a rejected proof simply
// returns the 1034 gate so the next official request re-verifies.
func (c *Client) persistedVerification(scope verificationScope) (verificationProof, bool) {
	if c.recordVault == nil {
		return verificationProof{}, false
	}
	c.proofMu.Lock()
	loaded, entry := c.proofLoaded, c.proofEntry
	c.proofMu.Unlock()
	if !loaded {
		var err error
		entry, err = c.recordVault.loadVerificationProof()
		if err != nil && !errors.Is(err, ErrNotFound) {
			return verificationProof{}, false
		}
		c.proofMu.Lock()
		c.proofEntry = entry
		c.proofLoaded = true
		c.proofMu.Unlock()
	}
	if entry.Challenge == "" || entry.scope() != scope {
		return verificationProof{}, false
	}
	return verificationProof{
		request:   &VerificationRequired{scope: entry.scope()},
		challenge: entry.Challenge,
		expires:   time.Now().Add(persistedProofLifetime),
		shared:    true,
	}, true
}
