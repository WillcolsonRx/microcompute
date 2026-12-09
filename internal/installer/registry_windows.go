//go:build windows

package installer

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	userEnvSubkey    = `Environment`
	machineEnvSubkey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	uninstallSubkey  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\MicroCompute`

	hwndBroadcast   = 0xffff
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
)

var (
	user32DLL        = syscall.NewLazyDLL("user32.dll")
	procSendMsgTimeW = user32DLL.NewProc("SendMessageTimeoutW")
)

// WindowsEnvStore persists PATH and Apps & Features metadata in the Windows Registry.
type WindowsEnvStore struct{}

func envKey(scope Scope) (registry.Key, string) {
	if scope == ScopeMachine {
		return registry.LOCAL_MACHINE, machineEnvSubkey
	}
	return registry.CURRENT_USER, userEnvSubkey
}

func uninstallRoot(scope Scope) registry.Key {
	if scope == ScopeMachine {
		return registry.LOCAL_MACHINE
	}
	return registry.CURRENT_USER
}

func (WindowsEnvStore) GetPath(scope Scope) (string, error) {
	root, sub := envKey(scope)
	k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	val, _, err := k.GetStringValue("Path")
	if err == registry.ErrNotExist {
		return "", nil
	}
	return val, err
}

func (WindowsEnvStore) SetPath(scope Scope, val string) error {
	root, sub := envKey(scope)
	k, _, err := registry.CreateKey(root, sub, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetExpandStringValue("Path", val)
}

func (WindowsEnvStore) BroadcastEnvChange() {
	envPtr, _ := syscall.UTF16PtrFromString("Environment")
	var result uintptr
	_, _, _ = procSendMsgTimeW.Call(
		uintptr(hwndBroadcast),
		uintptr(wmSettingChange),
		0,
		uintptr(unsafe.Pointer(envPtr)),
		uintptr(smtoAbortIfHung),
		uintptr(2000),
		uintptr(unsafe.Pointer(&result)),
	)
}

func (WindowsEnvStore) WriteUninstallEntry(scope Scope, meta UninstallMeta) error {
	k, _, err := registry.CreateKey(uninstallRoot(scope), uninstallSubkey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	_ = k.SetStringValue("DisplayName", meta.DisplayName)
	_ = k.SetStringValue("DisplayVersion", meta.DisplayVersion)
	_ = k.SetStringValue("Publisher", meta.Publisher)
	_ = k.SetStringValue("URLInfoAbout", meta.URLInfoAbout)
	_ = k.SetStringValue("DisplayIcon", meta.DisplayIcon)
	_ = k.SetStringValue("UninstallString", meta.UninstallString)
	_ = k.SetStringValue("InstallLocation", meta.InstallLocation)
	_ = k.SetDWordValue("EstimatedSize", meta.EstimatedSizeKB)
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	return nil
}

func (WindowsEnvStore) ReadUninstallEntry(scope Scope) (UninstallMeta, bool, error) {
	k, err := registry.OpenKey(uninstallRoot(scope), uninstallSubkey, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return UninstallMeta{}, false, nil
		}
		return UninstallMeta{}, false, err
	}
	defer k.Close()

	var m UninstallMeta
	m.DisplayName, _, _ = k.GetStringValue("DisplayName")
	m.DisplayVersion, _, _ = k.GetStringValue("DisplayVersion")
	m.Publisher, _, _ = k.GetStringValue("Publisher")
	m.UninstallString, _, _ = k.GetStringValue("UninstallString")
	m.InstallLocation, _, _ = k.GetStringValue("InstallLocation")
	return m, true, nil
}

func (WindowsEnvStore) DeleteUninstallEntry(scope Scope) error {
	err := registry.DeleteKey(uninstallRoot(scope), uninstallSubkey)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}
