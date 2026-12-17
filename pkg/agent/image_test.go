package agent

import (
	"debug/elf"
	"os"
	"path/filepath"
	"testing"

	"github.com/codefly-dev/core/agents/services"
	basev1 "github.com/codefly-dev/core/generated/go/codefly/base/v1"
	builderv1 "github.com/codefly-dev/core/generated/go/codefly/services/builder/v1"
	"github.com/codefly-dev/core/resources"
	"github.com/codefly-dev/runnable-go/pkg/generate"
)

func TestBuildServedImage(t *testing.T) {
	ctx := t.Context()
	a := &resources.Agent{Kind: resources.RunnableAgent, Publisher: "codefly.dev", Name: "go", Version: "0.0.1"}
	b := NewBuilder(a)
	req := &builderv1.BuildRequest{OutputDirectory: t.TempDir(), BuildContext: &builderv1.BuildContext{Kind: &builderv1.BuildContext_DockerBuildContext{DockerBuildContext: &builderv1.DockerBuildContext{DockerRepository: "local"}}}}
	if _, err := b.Build(ctx, req); err == nil {
		t.Fatal("build before Load")
	}
	r, err := resources.NewRunnable(ctx, "sample", a, "handler.go")
	if err != nil {
		t.Fatal(err)
	}
	r.WithDir(t.TempDir())
	r.SetModule("owner")
	r.Entrypoint.Inputs = generate.BuildInputs()
	if err := generate.Scaffold(r, r.Dir()); err != nil {
		t.Fatal(err)
	}
	b.runnable = r
	b.identity = &basev1.RunnableIdentity{Name: r.Name, Module: r.Module(), Workspace: "test", Version: r.Version}
	response, err := b.Build(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	plan := response.GetResult().GetDockerBuildPlan()
	if err = services.VerifyDockerBuildPlan(req.OutputDirectory, plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Files) != 2 || len(plan.Recipes) != 1 || plan.Recipes[0].Image != "local/owner/sample:"+r.Version {
		t.Fatalf("unexpected context: %v", plan)
	}
	f, err := elf.Open(filepath.Join(req.OutputDirectory, "runnable"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != elf.EM_X86_64 || f.Section(".interp") != nil {
		t.Fatal("expected static amd64 binary")
	}
	if _, err = b.Build(ctx, req); err == nil {
		t.Fatal("accepted a populated directory")
	}
	if _, err = os.Stat(filepath.Join(r.Dir(), generate.HarnessFile)); !os.IsNotExist(err) {
		t.Fatal("modified author tree")
	}
	req.OutputDirectory = t.TempDir()
	r.Entrypoint.Inputs = append(r.Entrypoint.Inputs, "../outside")
	if _, err = b.Build(ctx, req); err == nil {
		t.Fatal("accepted an escaping input")
	}
}
