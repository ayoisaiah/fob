//nolint:testpackage // Exercise the vault directory check directly.
package config

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsVaultDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fob")
	if err := ensureSecureDir(path); err != nil {
		t.Fatal(err)
	}

	if err := ensureSecureDir(path); err != nil {
		t.Fatal(err)
	}

	for _, rights := range []string{"GR", "GW"} {
		t.Run(rights, func(t *testing.T) {
			user, err := windows.GetCurrentProcessToken().GetTokenUser()
			if err != nil {
				t.Fatal(err)
			}

			sd, err := windows.SecurityDescriptorFromString(
				"D:(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;" + rights + ";;;WD)",
			)
			if err != nil {
				t.Fatal(err)
			}

			acl, _, err := sd.DACL()
			if err != nil {
				t.Fatal(err)
			}

			if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
				t.Fatal(err)
			}

			if err := ensureSecureDir(path); err == nil ||
				!strings.Contains(err.Error(), "insecure Windows ACL") {
				t.Fatalf("expected shared vault directory refusal, got %v", err)
			}
		})
	}
}
