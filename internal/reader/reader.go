// Package reader reads card IDs from RFID readers.
package reader

import (
	"context"
	"strings"
)

// Reader delivers card IDs until ctx is done.
type Reader interface {
	Run(ctx context.Context, cards chan<- string) error
}

// None never delivers cards (cards come in through the API or CLI only).
type None struct{}

func (None) Run(ctx context.Context, _ chan<- string) error {
	<-ctx.Done()
	return nil
}

// ValidID reports whether s looks like a card ID: digits only, 4..32 long.
// Shorter inputs are noise (a key pressed by accident).
func ValidID(s string) bool {
	if len(s) < 4 || len(s) > 32 {
		return false
	}
	return strings.Trim(s, "0123456789") == ""
}
