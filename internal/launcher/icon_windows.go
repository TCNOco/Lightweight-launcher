//go:build windows

package launcher

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"syscall"
	"unsafe"
)

const (
	appListIconSize     = 32
	biRGB               = 0
	dibRGBColors        = 0
	diNormal            = 0x0003
	fileAttributeNormal = 0x00000080
	shgfiIcon           = 0x000000100
	shgfiLargeIcon      = 0x000000000
	shgfiUseFileAttrs   = 0x000000010
)

var (
	iconUser32           = syscall.NewLazyDLL("user32.dll")
	iconGDI32            = syscall.NewLazyDLL("gdi32.dll")
	iconShell32          = syscall.NewLazyDLL("shell32.dll")
	privateExtractIconsW = iconUser32.NewProc("PrivateExtractIconsW")
	destroyIcon          = iconUser32.NewProc("DestroyIcon")
	drawIconEx           = iconUser32.NewProc("DrawIconEx")
	createCompatibleDC   = iconGDI32.NewProc("CreateCompatibleDC")
	deleteDC             = iconGDI32.NewProc("DeleteDC")
	createDIBSection     = iconGDI32.NewProc("CreateDIBSection")
	selectObject         = iconGDI32.NewProc("SelectObject")
	deleteObject         = iconGDI32.NewProc("DeleteObject")
	shGetFileInfoW       = iconShell32.NewProc("SHGetFileInfoW")
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

type shFileInfo struct {
	HIcon         uintptr
	IIcon         int32
	DwAttributes  uint32
	SzDisplayName [260]uint16
	SzTypeName    [80]uint16
}

func ExtractIconImage(path string, index int) (string, error) {
	return ExtractIconImageSize(path, index, streamDeckIconSize)
}

func ExtractAppListIconImage(path string, index int) (string, error) {
	return ExtractIconImageSize(path, index, appListIconSize)
}

func ExtractIconImageSize(path string, index, size int) (string, error) {
	hicon, err := extractIcon(path, index, size)
	if err != nil {
		return "", err
	}
	defer destroyIcon.Call(hicon)

	img, err := iconToImage(hicon, size)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func extractIcon(path string, index, size int) (uintptr, error) {
	hicon, err := extractEmbeddedIcon(path, index, size)
	if err == nil {
		return hicon, nil
	}
	if index != 0 {
		return 0, err
	}

	associated, associatedErr := extractAssociatedIcon(path)
	if associatedErr == nil {
		return associated, nil
	}
	return 0, err
}

func extractEmbeddedIcon(path string, index, size int) (uintptr, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}

	var hicon uintptr
	var iconID uint32
	ret, _, callErr := privateExtractIconsW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(index),
		uintptr(size),
		uintptr(size),
		uintptr(unsafe.Pointer(&hicon)),
		uintptr(unsafe.Pointer(&iconID)),
		1,
		0,
	)
	if ret == 0 || hicon == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, fmt.Errorf("no icon found in %s", path)
	}
	return hicon, nil
}

func extractAssociatedIcon(path string) (uintptr, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}

	attributes := uint32(0)
	flags := uint32(shgfiIcon | shgfiLargeIcon)
	if _, err := os.Stat(path); err != nil {
		attributes = fileAttributeNormal
		flags |= shgfiUseFileAttrs
	}

	var info shFileInfo
	ret, _, callErr := shGetFileInfoW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(attributes),
		uintptr(unsafe.Pointer(&info)),
		uintptr(unsafe.Sizeof(info)),
		uintptr(flags),
	)
	if ret == 0 || info.HIcon == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, fmt.Errorf("no associated icon found for %s", path)
	}
	return info.HIcon, nil
}

func iconToImage(hicon uintptr, size int) (*image.RGBA, error) {
	hdc, _, callErr := createCompatibleDC.Call(0)
	if hdc == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer deleteDC.Call(hdc)

	info := bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(size),
			Height:      -int32(size),
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
		},
	}

	var bits unsafe.Pointer
	hbitmap, _, callErr := createDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&info)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbitmap == 0 || bits == nil {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, fmt.Errorf("CreateDIBSection failed")
	}
	defer deleteObject.Call(hbitmap)

	oldObject, _, _ := selectObject.Call(hdc, hbitmap)
	if oldObject != 0 {
		defer selectObject.Call(hdc, oldObject)
	}

	ret, _, callErr := drawIconEx.Call(
		hdc,
		0,
		0,
		hicon,
		uintptr(size),
		uintptr(size),
		0,
		0,
		diNormal,
	)
	if ret == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, fmt.Errorf("DrawIconEx failed")
	}

	return dibBitsToRGBA(bits, size), nil
}

func dibBitsToRGBA(bits unsafe.Pointer, size int) *image.RGBA {
	src := unsafe.Slice((*byte)(bits), size*size*4)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	hasAlpha := false

	for i := 0; i < size*size; i++ {
		srcOffset := i * 4
		dstOffset := i * 4
		alpha := src[srcOffset+3]
		if alpha != 0 {
			hasAlpha = true
		}
		img.Pix[dstOffset] = src[srcOffset+2]
		img.Pix[dstOffset+1] = src[srcOffset+1]
		img.Pix[dstOffset+2] = src[srcOffset]
		img.Pix[dstOffset+3] = alpha
	}

	if !hasAlpha {
		for i := 0; i < size*size; i++ {
			dstOffset := i * 4
			if img.Pix[dstOffset] != 0 || img.Pix[dstOffset+1] != 0 || img.Pix[dstOffset+2] != 0 {
				img.Pix[dstOffset+3] = 255
			}
		}
	}

	return img
}
