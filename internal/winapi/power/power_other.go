//go:build !windows

package power

import "errors"

var errUnsupported = errors.New("system power commands require Windows")

func Lock() error                      { return errUnsupported }
func Sleep() error                     { return errUnsupported }
func Hibernate() error                 { return errUnsupported }
func Restart() error                   { return errUnsupported }
func Shutdown() error                  { return errUnsupported }
func SignOut() error                   { return errUnsupported }
func TurnOffDisplay() error            { return errUnsupported }
func EmptyRecycleBin() error           { return errUnsupported }
func OpenRecycleBin() error            { return errUnsupported }
func FlushDNS() error                  { return errUnsupported }
func ToggleWindowsTheme() (bool, error) { return false, errUnsupported }
