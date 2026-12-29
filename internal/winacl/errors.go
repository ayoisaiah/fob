//go:build windows

package winacl

import "errors"

var (
	errUntrustedFileOwner   = errors.New("untrusted Windows file owner")
	errMissingAccessControl = errors.New("missing Windows access restrictions")
	errInsecureACL          = errors.New("insecure Windows ACL: access granted to other users")
)
