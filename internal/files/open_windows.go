package files

import (
	"errors"
	"os"
	"syscall"
)

func openRegular(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info syscall.ByHandleFileInformation
	typ, err := syscall.GetFileType(h)
	if err == nil && typ == syscall.FILE_TYPE_DISK {
		err = syscall.GetFileInformationByHandle(h, &info)
		if err == nil && info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
			return os.NewFile(uintptr(h), path), nil
		}
	}
	syscall.CloseHandle(h)
	return nil, errors.New("cannot safely open formatting target")
}
