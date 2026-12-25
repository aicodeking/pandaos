package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

const (
	codeInvalid  = "invalid_argument"
	codeNotFound = "not_found"
	codeExists   = "already_exists"
	codeSpawn    = "spawn_failed"
	codeDenied   = "permission_denied"
)

func errnoOf(err error) syscall.Errno {
	var e syscall.Errno
	errors.As(err, &e)
	return e
}

// osErrorCode is the wire code of a failed system call, or "".
func osErrorCode(err error) string {
	switch errnoOf(err) {
	case syscall.ENOENT:
		return codeNotFound
	case syscall.ENOTDIR:
		return "not_a_directory"
	case syscall.EISDIR:
		return "is_a_directory"
	case syscall.EEXIST:
		return codeExists
	case syscall.ENOTEMPTY:
		return "not_empty"
	case syscall.EINVAL, syscall.ENAMETOOLONG:
		return codeInvalid
	case syscall.EACCES, syscall.EPERM:
		return codeDenied
	}
	return ""
}

// osErrorClass is the name the Python agent put before a system error, or "" for others.
func osErrorClass(err error) string {
	switch errnoOf(err) {
	case 0:
		return ""
	case syscall.ENOENT:
		return "FileNotFoundError"
	case syscall.ENOTDIR:
		return "NotADirectoryError"
	case syscall.EISDIR:
		return "IsADirectoryError"
	case syscall.EEXIST:
		return "FileExistsError"
	case syscall.EACCES, syscall.EPERM:
		return "PermissionError"
	}
	return "OSError"
}

func strerror(e syscall.Errno) string {
	s := e.Error() // glibc's text in lower case
	return strings.ToUpper(s[:1]) + s[1:]
}

func errnoText(e syscall.Errno, path string) string {
	s := fmt.Sprintf("[Errno %d] %s", int(e), strerror(e))
	if path != "" {
		s += ": " + reprString(path)
	}
	return s
}

// pyOSError is str() of the exception Python raises for the same failure.
func pyOSError(err error) string {
	e := errnoOf(err)
	if e == 0 {
		return err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return errnoText(e, le.Old) + " -> " + reprString(le.New)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return errnoText(e, pe.Path)
	}
	return errnoText(e, "")
}
