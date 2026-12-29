//go:build windows

package config

import "errors"

var errMissingAbsDataDir = errors.New("missing absolute data directory")
