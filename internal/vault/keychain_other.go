//go:build !darwin && !linux && !windows

package vault

type osKeychain struct{}

func (osKeychain) Set(string, []byte) error   { return ErrKeychainUnavailable }
func (osKeychain) Get(string) ([]byte, error) { return nil, ErrKeychainUnavailable }
func (osKeychain) Delete(string) error        { return ErrKeychainUnavailable }
