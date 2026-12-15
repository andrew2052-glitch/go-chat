package protocol

import (
	"fmt"
	"strings"
)

// Payload validates fields without consulting session or room state.
type Payload interface {
	Validate() error
}

func required(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}
