package flash

import (
	"github.com/godbus/dbus/v5"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxGate(t *testing.T) {
	sys := t.TempDir()
	put := func(name, value string) {
		p := filepath.Join(sys, "sdb", name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("dev", "8:16")
	put("diskseq", "77")
	put("ro", "0")
	put("removable", "1")
	put("queue/logical_block_size", "512")
	v := dbus.MakeVariant
	path := dbus.ObjectPath("/block_devices/sdb")
	drive := dbus.ObjectPath("/drives/reader")
	part := dbus.ObjectPath("/block_devices/sdb1")
	all := objects{
		path:  {blk: {"Device": v([]byte("/dev/sdb\x00")), "Drive": v(drive), "ReadOnly": v(false), "HintIgnore": v(false), "HintSystem": v(false), "Size": v(uint64(8 << 30)), "DeviceNumber": v(uint64(2064))}},
		drive: {service + ".Drive": {"MediaAvailable": v(true), "Optical": v(false), "ConnectionBus": v("usb")}},
		part:  {partition: {"Table": v(path)}, fsys: {"MountPoints": v([][]byte{[]byte("/run/media/alice/CARD\x00")})}},
	}
	probe := func() (linuxTarget, bool) { return linuxCandidate(all, path, sys) }
	d, ok := probe()
	if !ok || len(d.mounts) != 1 || d.mounts[0] != part {
		t.Fatal("SD reader excluded", d)
	}
	put("diskseq", "78")
	if now, ok := probe(); !ok || d.Key() == now.Key() {
		t.Fatal("replacement media accepted")
	}
	for _, k := range []string{"ReadOnly", "HintIgnore", "HintSystem"} {
		all[path][blk][k] = v(true)
		if _, ok := probe(); ok {
			t.Fatal(k)
		}
		all[path][blk][k] = v(false)
	}
	put("removable", "0")
	if _, ok := probe(); ok {
		t.Fatal("fixed disk")
	}
	put("removable", "1")
	all[part][service+".Swapspace"] = map[string]dbus.Variant{"Active": v(true)}
	if _, ok := probe(); ok {
		t.Fatal("swap")
	}
	delete(all[part], service+".Swapspace")
	for _, dir := range []string{"/", "/boot", "/home", "/media/../etc", "/var/lib", "/mnt"} {
		all[part][fsys]["MountPoints"] = v([][]byte{[]byte(dir)})
		if _, ok := probe(); ok {
			t.Fatal(dir)
		}
	}
	if err := checkLinuxFD(0, d); err == nil {
		t.Fatal("regular fd accepted")
	}
}
