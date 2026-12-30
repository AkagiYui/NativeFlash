package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"testing"

	"golang.org/x/image/draw"
)

func TestIcon(t *testing.T) {
	path := os.Getenv("FLASH_ICON")
	art := svg("512", "512", `<defs>
 <linearGradient id="tile" x1="0%" y1="0%" x2="10%" y2="100%"><stop stop-color="#293d55"/><stop offset="1" stop-color="#101824"/></linearGradient>
 <linearGradient id="top" x1="0%" y1="0%" x2="30%" y2="100%"><stop stop-color="#baffed"/><stop offset="1" stop-color="#45e6bf"/></linearGradient>
 </defs>
 <rect x="47" y="49" width="418" height="418" rx="97" fill="url(#tile)" stroke="#344960" stroke-width="3"/>
 <g stroke-linecap="round" stroke-linejoin="round">
 <path d="M121 288L256 360 391 288" fill="none" stroke="#21a9ad" stroke-width="30"/>
 <path d="M121 232L256 304 391 232" fill="none" stroke="#32d9b8" stroke-width="30"/>
 <path d="M121 177L256 110 391 177 256 245Z" fill="url(#top)" stroke="#8cfce1" stroke-width="21"/>
 <path d="M267 125L210 182H253L235 224 308 164H262Z" fill="#153445"/>
 </g>`)
	// Draw straight onto transparent RGBA. A window snapshot paints its own background.
	im := art.Image(1024, 1024, nil)
	if dir := os.Getenv("FLASH_RESOURCES"); dir != "" {
		exportResources(t, dir, im)
	}
	var pack bytes.Buffer
	pack.WriteString("icns")
	pack.Write(make([]byte, 4))
	for j, k := range []string{"icp4", "icp5", "icp6", "ic07", "ic08", "ic09", "ic10"} {
		n := 16 << j
		out := image.NewRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(out, out.Bounds(), im, im.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, out); err != nil {
			t.Fatal(err)
		}
		checkIconAlpha(t, buf.Bytes(), n)
		pack.WriteString(k)
		binary.Write(&pack, binary.BigEndian, uint32(buf.Len()+8))
		pack.Write(buf.Bytes())
	}
	binary.BigEndian.PutUint32(pack.Bytes()[4:8], uint32(pack.Len()))
	if path == "" {
		return
	}
	if err := os.WriteFile(path, pack.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func checkIconAlpha(t *testing.T, data []byte, n int) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, n, n) {
		t.Fatalf("expected %dpx icon, got %v", n, img.Bounds())
	}
	for i := 0; i < n; i++ {
		for _, p := range []image.Point{{i, 0}, {i, n - 1}, {0, i}, {n - 1, i}} {
			if _, _, _, a := img.At(p.X, p.Y).RGBA(); a != 0 {
				t.Fatalf("%dpx icon: nontransparent edge at %v (alpha %d)", n, p, a)
			}
		}
	}
	if _, _, _, a := img.At(n/2, n/2).RGBA(); a != 0xffff {
		t.Fatalf("%dpx icon: center should be opaque", n)
	}
}
