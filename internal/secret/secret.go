// Package secret keeps the GitHub token in the system credential store:
// macOS Keychain, Windows Credential Manager or the Linux Secret Service.
package secret

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const (
	service = "github-runner-docker"
	user    = "github.com"
)

// Load returns an empty string when no token is stored.
func Load() (string, error) {
	t, err := keyring.Get(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return t, err
}

func Save(token string) error { return keyring.Set(service, user, token) }

func Delete() error {
	if err := keyring.Delete(service, user); !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
