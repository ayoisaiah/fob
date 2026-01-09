package app

import (
	"github.com/ayoisaiah/fob/internal/apperr"
)

var (
	errServiceNameRequired = &apperr.Error{
		Message: "service name is required",
	}

	errDuplicateService = &apperr.Error{
		Message: "Error: Service '%s' already exists. Use --force to overwrite.",
	}

	errServiceNotFound = &apperr.Error{Message: "service not found in vault"}
)
