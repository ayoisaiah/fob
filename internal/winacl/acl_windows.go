// Package winacl defines Windows permissions for private fob data.
package winacl

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Attributes disables inherited permissions and grants only the current user full access.
func Attributes(directory bool) (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("identify current user: %w", err)
	}

	flags := ""
	if directory {
		flags = "OICI"
	}

	sid := user.User.Sid.String()

	sd, err := windows.SecurityDescriptorFromString(
		"O:" + sid + "D:P(A;" + flags + ";FA;;;" + sid + ")",
	)
	if err != nil {
		return nil, fmt.Errorf("create private ACL: %w", err)
	}

	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}, nil
}

// Check rejects untrusted owners and grants, including inherited grants.
func Check(sd *windows.SECURITY_DESCRIPTOR) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("identify current user: %w", err)
	}

	trusted := func(sid *windows.SID) bool {
		return sid != nil &&
			(sid.Equals(user.User.Sid) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid))
	}

	owner, _, err := sd.Owner()
	if err != nil || !trusted(owner) {
		return errors.New("untrusted Windows file owner")
	}

	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return errors.New("missing Windows access restrictions")
	}

	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return fmt.Errorf("read Windows access rule: %w", err)
		}

		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}

		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			!trusted((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			return errors.New("insecure Windows ACL: access granted to other users")
		}
	}

	return nil
}
