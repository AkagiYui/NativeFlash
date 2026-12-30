package flash

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// The storage provider knows boot/system flags. The raw handle independently
// supplies the device GUID, removable bit, media change counter and geometry.
// Keeping this parser independent of Win32 lets every host run its tests.
type winDisk struct {
	Number                                               *uint32
	Size, LogicalSectorSize                              int64
	BusType                                              uint32
	IsBoot, IsSystem, IsOffline, IsReadOnly, IsClustered *bool
	FriendlyName, SerialNumber, UniqueId, Path           string
	Volumes                                              []string
}

func (m winDisk) eligible() bool {
	for _, v := range []*bool{m.IsBoot, m.IsSystem, m.IsOffline, m.IsReadOnly, m.IsClustered} {
		if v == nil || *v {
			return false
		}
	}
	return m.Number != nil && m.Path != "" && (m.BusType == 7 || m.BusType == 12) &&
		(Disk{Size: m.Size, Block: m.LogicalSectorSize}).Fit(m.LogicalSectorSize) == nil
}

var volumePath = regexp.MustCompile(`(?i)^\\\\\?\\Volume\{[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\}\\$`)

func (m winDisk) id() string { return fmt.Sprintf("PhysicalDrive%d", *m.Number) }

func (m winDisk) match(desc, number, geometry, length, change []byte) (Disk, error) {
	le := binary.LittleEndian
	if !m.eligible() || len(desc) < 36 || desc[8] != 0 || desc[10] != 1 || le.Uint32(desc[28:]) != m.BusType ||
		len(number) < 40 || le.Uint32(number[12:]) != 7 || le.Uint32(number[16:]) != *m.Number ||
		bytes.Equal(number[20:36], make([]byte, 16)) ||
		len(geometry) < 24 || int64(le.Uint32(geometry[20:])) != m.LogicalSectorSize ||
		len(length) < 8 || int64(le.Uint64(length)) != m.Size || len(change) != 4 {
		return Disk{}, errChanged
	}
	bus := "USB"
	if m.BusType == 12 {
		bus = "SD"
	}
	name := strings.TrimSpace(m.FriendlyName)
	if name == "" {
		name = bus + " Media"
	}
	// Drive letters and mounted paths can change after a dismount.
	m.Volumes = nil
	data, _ := json.Marshal(m)
	h := sha256.New()
	h.Write(data)
	h.Write(number[20:36])
	h.Write(change)
	return Disk{m.id(), name, bus, m.Size, m.LogicalSectorSize, le.Uint64(h.Sum(nil))}, nil
}
