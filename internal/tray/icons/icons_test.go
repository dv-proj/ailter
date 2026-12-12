package icons_test

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"

	"github.com/dv-proj/ailter/internal/tray/icons"
)

// osLinux is the GOOS value that selects the PNG icon set.
const osLinux = "linux"

func TestIcons(t *testing.T) {
	for _, k := range []icons.Kind{icons.Running, icons.Stopped, icons.DryRun} {
		img, err := png.Decode(bytes.NewReader(icons.Data(k, osLinux)))
		if err != nil || img.Bounds().Dx() != 64 {
			t.Fatalf("%s png: %v", k, err)
		}
		ico := icons.Data(k, "windows")
		if len(ico) < 22 || binary.LittleEndian.Uint16(ico[2:]) != 1 || binary.LittleEndian.Uint16(ico[4:]) != 3 {
			t.Fatalf("%s ico header", k)
		}
		for i, size := range []int{16, 32, 48} {
			e := ico[6+16*i:]
			if int(e[0]) != size {
				t.Fatalf("%s ico entry %d is %d px", k, i, e[0])
			}
			n, off := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
			if int(off+n) > len(ico) {
				t.Fatalf("%s ico entry %d overflows", k, i)
			}
		}
	}
	if bytes.Equal(icons.Data(icons.Running, osLinux), icons.Data(icons.DryRun, osLinux)) || bytes.Equal(icons.Data(icons.Running, osLinux), icons.Data(icons.Stopped, osLinux)) {
		t.Fatal("icons must differ")
	}
}
