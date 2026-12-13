package service

import (
	"errors"
	"time"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

// Clipboard is the system clipboard. The application provides an
// implementation backed by the platform.
type Clipboard interface {
	SetText(text string) bool
	Text() (string, bool)
}

// CodeService copies codes and clears the clipboard afterwards.
//
// The frontend never receives a secret: it asks for a code by id and the
// copying happens here.
type CodeService struct {
	vault     *core.Vault
	clipboard Clipboard
	// clearAfter is how long a copied code stays on the clipboard.
	clearAfter time.Duration
	// timer cancels a pending clipboard wipe.
	timer *time.Timer
	// last is the value that was copied, so a wipe does not destroy
	// something the user copied in the meantime.
	last string
}

// NewCodeService creates a CodeService.
func NewCodeService(vault *core.Vault, clipboard Clipboard) *CodeService {
	return &CodeService{
		vault:      vault,
		clipboard:  clipboard,
		clearAfter: 30 * time.Second,
	}
}

// Copy copies the code of an account to the clipboard.
//
// It returns the code that was copied so the frontend can show a
// confirmation.
func (s *CodeService) Copy(id int64) (string, error) {
	if !s.vault.Unlocked() {
		return "", errors.New("the vault is locked")
	}
	accounts, err := s.vault.Store().Accounts()
	if err != nil {
		return "", err
	}
	for _, a := range accounts {
		if a.ID != id {
			continue
		}
		code, _, err := a.Code(time.Now())
		if err != nil {
			return "", err
		}
		if !s.clipboard.SetText(code) {
			return "", errors.New("could not write to the clipboard")
		}
		s.scheduleClear(code)
		return code, nil
	}
	return "", errors.New("no such account")
}

// CopyLatest copies the code of the most recently used account.
//
// The accounts are ordered by issuer and name, so "latest" means the first
// one the user sees, which is what a quick shortcut should copy.
func (s *CodeService) CopyLatest() (string, error) {
	if !s.vault.Unlocked() {
		return "", errors.New("the vault is locked")
	}
	accounts, err := s.vault.Store().Accounts()
	if err != nil {
		return "", err
	}
	for _, a := range accounts {
		if a.Type != core.TypeTOTP {
			continue
		}
		code, _, err := a.Code(time.Now())
		if err != nil {
			continue
		}
		if !s.clipboard.SetText(code) {
			return "", errors.New("could not write to the clipboard")
		}
		s.scheduleClear(code)
		return code, nil
	}
	return "", errors.New("there is no account to copy")
}

// ClearClipboard empties the clipboard right away.
func (s *CodeService) ClearClipboard() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.last = ""
	s.clipboard.SetText("")
}

// scheduleClear arranges for the clipboard to be wiped after the delay.
//
// The clipboard is only wiped when it still holds the code this app put
// there, so copying something else in the meantime is not undone.
func (s *CodeService) scheduleClear(code string) {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.last = code
	s.timer = time.AfterFunc(s.clearAfter, func() {
		current, ok := s.clipboard.Text()
		if !ok || current != s.last {
			return
		}
		s.clipboard.SetText("")
	})
}
