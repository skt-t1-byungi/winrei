package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tc-hib/winres/version"
)

func TestPreviewResources(t *testing.T) {
	t.Chdir("..")
	name := filepath.Join(t.TempDir(), "preview.syso")
	if err := build(name, ""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(host + "rsrc_windows_amd64.syso")
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("regenerate preview resources with go -C tools/mygo run ./winres", err)
	}
}

func TestReleaseVersion(t *testing.T) {
	v, err := metadata("v1.2.30-alpha.42")
	if err != nil || v.FileVersion != [4]uint16{1, 2, 30, 42} || v.ProductVersion != v.FileVersion ||
		(*v.Table()[version.LangDefault])[version.ProductVersion] != "1.2.30-alpha.42" {
		t.Fatal(v, err)
	}
	for _, tag := range []string{"v1.0.0", "v0.1.0-alpha.0", "v1.0.0-alpha.65536"} {
		if _, err := metadata(tag); err == nil {
			t.Error("accepted", tag)
		}
	}
}
