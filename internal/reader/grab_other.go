//go:build !linux

package reader

import "os"

func grab(*os.File) error { return nil }
