// Package secret keeps tokens in the system credential store: macOS Keychain,
// Windows Credential Manager or the Linux Secret Service.
package secret

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const service = "runpier"

// GitHub is the account of the GitHub token. For GitLab it is the address, so
// that a token is never sent to another server after a change of the settings.
const GitHub = "github.com"

// Load returns an empty string when no token is stored.
func Load(account string) (string, error) {
	t, err := keyring.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return t, err
}

func Save(account, token string) error { return keyring.Set(service, account, token) }

func Delete(account string) error {
	if err := keyring.Delete(service, account); !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
