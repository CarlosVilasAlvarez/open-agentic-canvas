package chromium

import "syscall"

// installed are the places where a browser is found besides the PATH.
func installed() []string { return nil }

// childAttributes puts Chromium in a group of its own, which the system ends with the server.
func childAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
