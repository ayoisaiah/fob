package app_test

import (
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func exportTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// Give Everyone inherited read access to expose accidental inheritance.
	sd, err := windows.SecurityDescriptorFromString("D:(A;OICI;GR;;;WD)(A;OICI;FA;;;OW)")
	if err != nil {
		t.Fatal(err)
	}

	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}

	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}

	return dir
}

func assertPrivateExport(t *testing.T, path string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil || len(data) <= 8 {
		t.Fatalf("expected a readable, nonempty export: %v", err)
	}

	sd, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		t.Fatal(err)
	}

	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("export can inherit access rules: %v", err)
	}

	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 1 {
		t.Fatalf("expected one access rule on %s: %v", path, err)
	}

	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}

	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
		!user.User.Sid.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
		t.Fatalf("only the current user should have access to %s", path)
	}
}
