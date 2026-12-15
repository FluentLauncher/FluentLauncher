//go:build !windows

package hostservices

import (
	"errors"
	"os"
)

func replaceFile(source, destination string) error {
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	if err := os.Remove(destination); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(source, destination)
}

func (s *Store) GetSecret(pluginID, key string) (string, bool, error) {
	return "", false, errors.New("secret storage requires Windows DPAPI")
}

func (s *Store) SetSecret(pluginID, key, value string) error {
	return errors.New("secret storage requires Windows DPAPI")
}

func (s *Store) DeleteSecret(pluginID, key string) error {
	return errors.New("secret storage requires Windows DPAPI")
}
