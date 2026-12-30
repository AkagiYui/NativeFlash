package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// Make resource objects on the build host in an isolated staging directory.
func exportResources(t *testing.T, dir string, im image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "NativeFlash.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	var rs winres.ResourceSet
	ico, err := winres.NewIconFromResizedImage(im, []int{16, 24, 32, 48, 64, 128, 256})
	if err != nil {
		t.Fatal(err)
	}
	if err = rs.SetIcon(winres.ID(1), ico); err != nil {
		t.Fatal(err)
	}
	rs.SetManifest(winres.AppManifest{ExecutionLevel: winres.RequireAdministrator, DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true, LongPathAware: true})
	ver := [4]uint16{0, 3, 0, 0}
	info := version.Info{FileVersion: ver, ProductVersion: ver}
	info.Set(0, version.ProductName, "NativeFlash")
	info.Set(0, version.FileDescription, "NativeFlash")
	info.Set(0, version.ProductVersion, appVersion)
	info.Set(0, version.FileVersion, appVersion)
	rs.SetVersionInfo(info)
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
		obj, e := os.Create(filepath.Join(dir, "icon_windows_"+string(arch)+".syso"))
		if e != nil {
			t.Fatal(e)
		}
		if e = rs.WriteObject(obj, arch); e != nil {
			t.Fatal(e)
		}
		if e = obj.Close(); e != nil {
			t.Fatal(e)
		}
	}
}
