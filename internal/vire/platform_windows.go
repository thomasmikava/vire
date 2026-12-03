package vire

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func accountConfigDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
}

func replaceFile(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func configureProcess(cmd *exec.Cmd, detached bool) {
	const newProcessGroup = 0x200
	const detachedProcess = 0x8
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: newProcessGroup}
	if detached {
		cmd.SysProcAttr.CreationFlags |= detachedProcess
	}
}

func stopProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	// The capture container is removed independently, which also stops its descendants.
	return cmd.Process.Kill()
}
