package config

import "errors"

var (
	errResolvePath     = errors.New("could not resolve path")
	errCreateConfigDir = errors.New("failed to create config directory")
	errCheckConfigDir  = errors.New("failed to check config directory")
	errWriteConfig     = errors.New("writing default config failed")
	errReadConfig      = errors.New("reading config file failed")
)
