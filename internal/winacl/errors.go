//go:build windows

package winacl

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errIdentifyCurrentUser  = &apperr.Error{Message: "identify current user"}
	errCreatePrivateACL     = &apperr.Error{Message: "create private ACL"}
	errUntrustedFileOwner   = &apperr.Error{Message: "untrusted Windows file owner"}
	errMissingAccessControl = &apperr.Error{Message: "missing Windows access restrictions"}
	errReadAccessRule       = &apperr.Error{Message: "read Windows access rule"}
	errInsecureACL          = &apperr.Error{
		Message: "insecure Windows ACL: access granted to other users",
	}
)
