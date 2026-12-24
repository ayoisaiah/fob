//go:build windows

package app

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errCreatePrivateExport = &apperr.Error{Message: "create private export"}
	errCheckExportPerms    = &apperr.Error{Message: "check export permissions"}
	errCheckPassFilePerms  = &apperr.Error{Message: "check password file permissions"}
	errPassFilePermsWin    = &apperr.Error{
		Message: "password file %q has insecure permissions",
	}
)
