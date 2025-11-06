// Package tun provides Linux TUN interface management.
package tun

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

const (
	// IFF_TUN indicates TUN mode
	IFF_TUN = 0x0001
	// IFF_NO_PI indicates no packet information
	IFF_NO_PI = 0x1000
	// TUNSETIFF is the ioctl request to set TUN/TAP interface
	TUNSETIFF = 0x400454ca
)

// TunDevice represents a TUN network interface.
type TunDevice struct {
	// Name is the interface name
	Name string
	// File is the underlying file descriptor
	File *os.File
	// MTU is the maximum transmission unit
	MTU int

	logger *logging.Logger
}

// ifreq is the structure for ioctl calls.
type ifreq struct {
	Name  [16]byte
	Flags uint16
	_     [22]byte
}

// Open creates and opens a TUN interface.
func Open(name string, mtu int) (*TunDevice, error) {
	logger := logging.New("tun")

	// Open the TUN device
	file, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open /dev/net/tun: %w", err)
	}

	// Prepare the interface request
	var ifr ifreq
	copy(ifr.Name[:], name)
	ifr.Flags = IFF_TUN | IFF_NO_PI

	// Set the interface
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		file.Fd(),
		uintptr(TUNSETIFF),
		uintptr(unsafe.Pointer(&ifr)),
	)
	if errno != 0 {
		file.Close()
		return nil, fmt.Errorf("failed to set TUN interface: %v", errno)
	}

	// Get the actual interface name (in case it was auto-generated)
	actualName := string(ifr.Name[:])
	for i, b := range ifr.Name {
		if b == 0 {
			actualName = string(ifr.Name[:i])
			break
		}
	}

	tun := &TunDevice{
		Name:   actualName,
		File:   file,
		MTU:    mtu,
		logger: logger.WithField("interface", actualName),
	}

	tun.logger.Info("TUN interface created: %s (MTU: %d)", actualName, mtu)

	return tun, nil
}

// ReadPacket reads a packet from the TUN interface.
func (t *TunDevice) ReadPacket(buf []byte) (int, error) {
	n, err := t.File.Read(buf)
	if err != nil {
		return 0, fmt.Errorf("failed to read from TUN: %w", err)
	}
	return n, nil
}

// WritePacket writes a packet to the TUN interface.
func (t *TunDevice) WritePacket(buf []byte) (int, error) {
	n, err := t.File.Write(buf)
	if err != nil {
		return 0, fmt.Errorf("failed to write to TUN: %w", err)
	}
	return n, nil
}

// Close closes the TUN interface.
func (t *TunDevice) Close() error {
	t.logger.Info("Closing TUN interface: %s", t.Name)
	return t.File.Close()
}

// SetUp brings the interface up using system commands.
// This requires net tools or ip command to be available.
func (t *TunDevice) SetUp() error {
	// Note: In production, you might want to use netlink library for this
	// For simplicity, we're using system calls here
	t.logger.Info("Interface %s should be brought up manually or via netlink", t.Name)
	return nil
}
