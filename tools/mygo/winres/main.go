// Command winres builds the Host's amd64 resource object for Go's linker.
// Run from the repository root with go -C tools/mygo run ./winres.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const host = "../../cmd/winrei-host/"

func main() {
	output := flag.String("out", host+"rsrc_windows_amd64.syso", "output object")
	source := flag.String("exe", "", "stamp the release version on this unsigned preview instead")
	flag.Parse()
	if err := build(*output, *source); err != nil {
		log.Fatal(err)
	}
}

func build(output, source string) error {
	var tag string
	if source != "" {
		tag = os.Getenv("WINREI_VERSION")
	}
	info, err := metadata(tag)
	if err != nil {
		return err
	}
	manifest, err := os.ReadFile(host + "app.manifest")
	if err != nil {
		return err
	}
	var resources winres.ResourceSet
	manifest = bytes.ReplaceAll(manifest, []byte("\r\n"), []byte("\n"))
	if err := resources.Set(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault, manifest); err != nil {
		return err
	}
	mark, err := os.ReadFile("../../internal/design/assets/mark-color.svg")
	if err != nil {
		return err
	}
	svg := ui.MustParseSVG(mark)
	var images []image.Image
	for _, size := range []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256} {
		images = append(images, svg.Image(size, size, nil))
	}
	icon, err := winres.NewIconFromImages(images)
	if err != nil {
		return err
	}
	// MyGo loads the large and small window icons from group 1.
	if err := resources.SetIcon(winres.ID(1), icon); err != nil {
		return err
	}
	resources.SetVersionInfo(info)
	if source != "" {
		in, err := os.Open(source)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if err != nil {
			return err
		}
		if err := resources.WriteToEXE(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
	var obj bytes.Buffer
	if err := resources.WriteObject(&obj, winres.ArchAMD64); err != nil {
		return err
	}
	return os.WriteFile(output, obj.Bytes(), 0644)
}

func metadata(tag string) (version.Info, error) {
	var info version.Info
	info.Flags.Prerelease = true
	v := [4]uint16{0, 0, 1, 1} // private preview, matching the Mac bundle
	product := "0.0.1-preview"
	if tag != "" {
		m := regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-alpha\.([1-9][0-9]*)$`).FindStringSubmatch(tag)
		if m == nil {
			return info, fmt.Errorf("invalid alpha tag %q", tag)
		}
		for i, part := range m[1:] {
			n, err := strconv.ParseUint(part, 10, 16)
			if err != nil {
				return info, err
			}
			v[i] = uint16(n)
		}
		product = strings.TrimPrefix(tag, "v")
	}
	info.FileVersion, info.ProductVersion = v, v
	for key, value := range map[string]string{
		version.ProductName:     "WinRei",
		version.FileDescription: "WinRei Host",
		version.InternalName:    "WinReiHost",
		version.FileVersion:     fmt.Sprintf("%d.%d.%d.%d", v[0], v[1], v[2], v[3]),
		version.ProductVersion:  product,
	} {
		if err := info.Set(version.LangDefault, key, value); err != nil {
			return info, err
		}
	}
	return info, nil
}
