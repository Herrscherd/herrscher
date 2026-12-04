//go:build unix

package host

import "syscall"

const memberNoFollow = syscall.O_NOFOLLOW
