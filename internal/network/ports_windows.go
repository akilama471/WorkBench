//go:build windows

package network

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	iphlpapi                    = syscall.NewLazyDLL("iphlpapi.dll")
	procGetExtendedTcpTable     = iphlpapi.NewProc("GetExtendedTcpTable")
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procQueryFullProcessImgName = kernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	afInet                 = 2
	tcpTableOwnerPidListen = 3
)

type mibTcpRowOwnerPid struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPid  uint32
}

// Owner inspects the Windows TCP listener table for the process listening on port.
func Owner(port int) (OwnerInfo, bool) {
	if port <= 0 || port > 65535 {
		return OwnerInfo{}, false
	}

	var size uint32
	_, _, _ = procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afInet, tcpTableOwnerPidListen, 0)
	if size == 0 {
		return OwnerInfo{}, false
	}

	buf := make([]byte, size)
	r1, _, _ := procGetExtendedTcpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		tcpTableOwnerPidListen,
		0,
	)
	if r1 != 0 || len(buf) < 4 {
		return OwnerInfo{}, false
	}

	numEntries := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibTcpRowOwnerPid{})
	offset := unsafe.Sizeof(uint32(0))

	for i := uint32(0); i < numEntries; i++ {
		pos := offset + uintptr(i)*rowSize
		if pos+rowSize > uintptr(len(buf)) {
			break
		}
		row := (*mibTcpRowOwnerPid)(unsafe.Pointer(&buf[pos]))
		// LocalPort is stored in network byte order in the low 16 bits.
		p := int(uint16(row.LocalPort>>8) | uint16(row.LocalPort<<8))
		if p == port {
			pid := int(row.OwningPid)
			return OwnerInfo{
				PID:  pid,
				Name: processName(pid),
			}, true
		}
	}
	return OwnerInfo{}, false
}

func processName(pid int) string {
	if pid == 4 {
		return "System"
	}
	const processQueryLimitedInfo = 0x1000
	h, err := syscall.OpenProcess(processQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)

	buf := make([]uint16, 260)
	n := uint32(len(buf))
	r1, _, _ := procQueryFullProcessImgName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r1 == 0 || n == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:n]))
}
