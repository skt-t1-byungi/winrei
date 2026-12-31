package host

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/skt-t1-byungi/winrei/internal/workspace"
)

// A finished build must not leave servers that keep its workspace busy. Two
// libraries make MSBuild start another node besides the compiler server.
func TestDotnetBuildFreesWorkspace(t *testing.T) {
	version, err := exec.Command("dotnet", "--version").Output()
	if err != nil {
		t.Skip("requires a .NET SDK")
	}
	major, _, _ := strings.Cut(string(version), ".")
	t.Setenv("DOTNET_CLI_TELEMETRY_OPTOUT", "1")
	t.Setenv("DOTNET_CLI_WORKLOAD_UPDATE_NOTIFY_DISABLE", "true")
	t.Setenv("NuGetAudit", "false")
	h, who, r, _ := fixture(t, "build")
	r.Dir = "작업 공간"
	in := Input{Payload: map[string][]byte{}}
	add := func(name, text string) {
		name = r.Dir + "/" + name
		in.Files = append(in.Files, fileOf(name, []byte(text)))
		in.Payload[name] = []byte(text)
	}
	project := func(name, kind, refs string) {
		add(name+"/"+name+".csproj", fmt.Sprintf(`<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>%s</OutputType><TargetFramework>net%s.0</TargetFramework><UseAppHost>false</UseAppHost></PropertyGroup><ItemGroup>%s</ItemGroup></Project>`, kind, major, refs))
	}
	project("App", "Exe", `<ProjectReference Include="../One/One.csproj" /><ProjectReference Include="../Two/Two.csproj" />`)
	add("App/Program.cs", `class Program { static void Main() { System.Console.Write(One.Text + Two.Text); } }`)
	for _, name := range []string{"One", "Two"} {
		project(name, "Library", "")
		add(name+"/"+name+".cs", fmt.Sprintf(`public static class %s { public const string Text = "%[1]s"; }`, name))
	}
	r.InputID = workspace.InputID(in.Files)
	for i, args := range [][]string{{"build", "App/App.csproj", "-m"}, {"App/bin/Debug/net" + major + ".0/App.dll"}} {
		r.RequestID, r.Program, r.Args = fmt.Sprint("dotnet-", i), "dotnet", args
		j, res, err := h.Start(who, r, in, Options{})
		if err != nil {
			t.Fatal(r.RequestID, res.State, err)
		}
		in.Payload = nil
		t.Cleanup(func() {
			j.child.StopFamily() // a no-op after a free workspace
			<-j.Done()
		})
		select {
		case <-j.directDone:
		case <-time.After(90 * time.Second):
			t.Fatal("command timed out")
		}
		if x := j.result.Exit; x == nil || x.Code != 0 || i == 1 && string(x.Stdout.Bytes) != "OneTwo" {
			t.Fatal("command failed", j.result.State, j.directErr, x)
		}
		select {
		case <-j.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("something still uses the workspace after ", args)
		}
	}
}
