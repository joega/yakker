package recording

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Recording paths and schedules belong to this machine, not roaming data.
func recordingDataHome() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
}

func availableBytes(path string) (int64, error) {
	dir, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available uint64
	if err := windows.GetDiskFreeSpaceEx(dir, &available, nil, nil); err != nil {
		return 0, err
	}
	return int64(min(available, math.MaxInt64)), nil
}

func LocalStorageSupported() bool { return true }

// FlushFileBuffers requires a writable file. Flush data before publishing
// with a write-through move instead of flushing read-only directory handles.
func syncDirectory(*os.File) error { return nil }
func replaceIndex(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func checkRecordingAccess(path string) error {
	f, err := openWindowsPath(path, windows.FILE_WRITE_DATA|windows.FILE_TRAVERSE|windows.FILE_READ_ATTRIBUTES, true)
	if err != nil {
		return err
	}
	return f.Close()
}

func openWindowsPath(path string, access uint32, directory bool) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	h, err := windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	if err = checkWindowsHandle(h, directory, false); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func checkWindowsHandle(h windows.Handle, directory, private bool) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory || (!directory && info.NumberOfLinks != 1) {
		return errors.New("unexpected link or file type in Yakker storage")
	}
	if !private {
		return nil
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(user.User.Sid) {
		return errors.New("Yakker storage must belong to the current user")
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return errors.New("missing access controls on Yakker storage")
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return err
		}
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return errors.New("unsupported access rule on Yakker storage")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !sid.Equals(owner) && !sid.IsWellKnown(windows.WinLocalSystemSid) && !sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			return fmt.Errorf("Yakker storage grants access to another account (%s)", sid)
		}
	}
	return nil
}

func ownedDirectory(path string, _ os.FileMode) error {
	f, err := openWindowsPath(path, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES, true)
	if err != nil {
		return err
	}
	defer f.Close()
	return checkWindowsHandle(windows.Handle(f.Fd()), true, true)
}

func lockFile(dir, name string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return nil, err
	}
	sd, err := privateDescriptor()
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	if err = windows.CreateDirectory(path, sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	if err = ownedDirectory(dir, 0077); err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	// Deny sharing, including deletion, for the lifetime of the manager.
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, sa, windows.OPEN_ALWAYS, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, ErrRecorderOwned
	}
	if err != nil {
		return nil, err
	}
	if err = checkWindowsHandle(h, false, true); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return os.NewFile(uintptr(h), filepath.Join(dir, name)), nil
}

func openClipFile(path string) (*os.File, error) {
	return openWindowsPath(path, windows.GENERIC_READ, false)
}
func openMetadataAt(root *os.Root, name string, limit int64) (*os.File, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > limit {
		return nil, errors.New("invalid metadata file")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!os.SameFile(before, info) || info.Size() > limit) {
		err = errors.New("metadata changed while opening")
	}
	if err == nil {
		err = checkWindowsHandle(windows.Handle(f.Fd()), false, true)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func privateMetadataDirectory(root *os.Root, _ os.FileInfo) bool {
	f, err := root.Open(".")
	if err != nil {
		return false
	}
	defer f.Close()
	return checkWindowsHandle(windows.Handle(f.Fd()), true, true) == nil
}

func privateDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	return windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")(A;OICI;FA;;;SY)")
}

// Attach the private ACL at creation, even on volumes with different
// inherited permissions. Open relative to the pinned parent, like os.Root.
func createPrivateAt(root *os.Root, name string, directory bool) (*os.File, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return nil, os.ErrInvalid
	}
	parent, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	sd, err := privateDescriptor()
	if err != nil {
		return nil, err
	}
	obj, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(parent.Fd()), ObjectName: obj, SecurityDescriptor: sd, Attributes: windows.OBJ_CASE_INSENSITIVE}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var status windows.IO_STATUS_BLOCK
	kind := uint32(windows.FILE_NON_DIRECTORY_FILE)
	if directory {
		kind = windows.FILE_DIRECTORY_FILE
	}
	err = windows.NtCreateFile(&h, windows.FILE_GENERIC_WRITE|windows.FILE_READ_ATTRIBUTES, &oa, &status, nil, 0, windows.FILE_SHARE_READ, windows.FILE_CREATE, kind|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if e, ok := err.(windows.NTStatus); ok {
		return nil, e.Errno()
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), filepath.Join(root.Name(), name))
	if err := checkWindowsHandle(h, directory, true); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func createMetadataFile(root *os.Root, name string) (*os.File, error) {
	return createPrivateAt(root, name, false)
}
func createIndexTemp(dir string) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return createMetadataFile(root, ".recordings-"+rand.Text()+".tmp")
}
func createBackupDir(base *os.Root) error {
	f, err := createPrivateAt(base, "metadata-backups", true)
	if err != nil {
		return err
	}
	return f.Close()
}
