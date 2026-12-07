package orchestration

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const evidenceWindowsShare = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

func openEvidencePath(root, name string) (*os.File, error) {
	volume := filepath.VolumeName(root)
	if volume == "" || strings.HasPrefix(volume, `\\?\`) || strings.HasPrefix(volume, `\\.\`) {
		return nil, errors.New("evidence root requires a standard absolute volume path")
	}
	volumePath, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return nil, err
	}
	parent, err := windows.CreateFile(volumePath, windows.FILE_GENERIC_READ, evidenceWindowsShare, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open evidence volume", Path: volume, Err: err}
	}
	defer func() { _ = windows.CloseHandle(parent) }()
	if err := checkWindowsEvidenceHandle(parent, true); err != nil {
		return nil, err
	}
	rootParts := strings.Trim(filepath.ToSlash(strings.TrimPrefix(root, volume)), "/")
	relative := name
	if rootParts != "" {
		relative = rootParts + "/" + name
	}
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		directory := i < len(parts)-1
		child, err := openWindowsEvidenceChild(parent, part, directory)
		if err != nil {
			return nil, &os.PathError{Op: "open evidence without reparses", Path: relative, Err: err}
		}
		if !directory {
			return os.NewFile(uintptr(child), filepath.FromSlash(name)), nil
		}
		_ = windows.CloseHandle(parent)
		parent = child
	}
	return nil, errors.New("evidence path is empty")
}

func openWindowsEvidenceChild(parent windows.Handle, part string, directory bool) (windows.Handle, error) {
	if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `\:/`) || strings.TrimRight(part, ". ") != part {
		return 0, errors.New("unsafe evidence path component")
	}
	name, err := windows.NewNTUnicodeString(part)
	if err != nil {
		return 0, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{
		RootDirectory: parent,
		ObjectName:    name,
		Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
	}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	var status windows.IO_STATUS_BLOCK
	var child windows.Handle
	options := uint32(windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if directory {
		options |= windows.FILE_DIRECTORY_FILE
	} else {
		options |= windows.FILE_NON_DIRECTORY_FILE
	}
	err = windows.NtCreateFile(&child, windows.FILE_GENERIC_READ, &attributes, &status, nil, 0,
		evidenceWindowsShare, windows.FILE_OPEN, options, 0, 0)
	if err != nil {
		return 0, err
	}
	if err := checkWindowsEvidenceHandle(child, directory); err != nil {
		_ = windows.CloseHandle(child)
		return 0, err
	}
	return child, nil
}

func checkWindowsEvidenceHandle(handle windows.Handle, directory bool) error {
	fileType, err := windows.GetFileType(handle)
	if err != nil || fileType != windows.FILE_TYPE_DISK {
		return errors.New("evidence must be on a disk file system")
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	attributes := info.FileAttributes
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		(attributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory {
		return errors.New("evidence path refers to a reparse point or an unexpected file type")
	}
	return nil
}
