package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"

	"github.com/codefly-dev/core/agents/services"
	builderv1 "github.com/codefly-dev/core/generated/go/codefly/services/builder/v1"
	"github.com/codefly-dev/core/resources"
	"github.com/codefly-dev/runnable-go/pkg/generate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Build prepares an isolated, single-platform context. Only the CLI runs Docker.
func (b *Builder) Build(ctx context.Context, req *builderv1.BuildRequest) (*builderv1.BuildResponse, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.runnable == nil {
		return nil, status.Error(codes.FailedPrecondition, "load a Runnable before building")
	}
	dir := req.GetOutputDirectory()
	docker := req.GetBuildContext().GetDockerBuildContext()
	if services.ValidateBuildRequestOutputDirectory(req) != nil || dir == "" || docker.GetDockerRepository() == "" {
		return nil, status.Error(codes.InvalidArgument, "an absolute output directory and image repository are required")
	}
	if docker.GetImageDigest() != "" || len(docker.GetImageBindings()) != 0 || req.GetExecution() != nil {
		return nil, status.Error(codes.InvalidArgument, "image overrides and execution bindings are unsupported")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		return nil, status.Error(codes.InvalidArgument, "image context must be an empty directory")
	}
	if err = b.compile(ctx, dir); err != nil {
		return nil, err
	}
	const dockerfile = "FROM scratch\nCOPY --chmod=0555 runnable /runnable\nUSER 65532:65532\nENTRYPOINT [\"/runnable\"]\n"
	if err = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0600); err != nil {
		return nil, err
	}
	image := &resources.DockerImage{Repository: docker.GetDockerRepository(), Name: path.Join(b.identity.Module, b.identity.Name), Tag: b.identity.Version}
	plan, err := services.BuildDockerBuildPlan(dir, []*builderv1.DockerBuildRecipe{{
		Name: "app", Image: image.FullName(), Platforms: []string{"linux/amd64"}, Dockerfile: "Dockerfile", Context: ".",
		ContextRoot: builderv1.RecipeContextRoot_RECIPE_CONTEXT_ROOT_OUTPUT,
	}})
	if err != nil {
		return nil, err
	}
	return &builderv1.BuildResponse{State: &builderv1.BuildStatus{State: builderv1.BuildStatus_SUCCESS}, Result: &builderv1.BuildResult{
		Version: b.identity.Version, Kind: &builderv1.BuildResult_DockerBuildPlan{DockerBuildPlan: plan},
	}}, nil
}

// Compile only declared inputs. Regenerate in private staging so an image build
// cannot overwrite the author's working tree or compile stale generated files.
func (b *Builder) compile(ctx context.Context, dir string) error {
	src, err := os.MkdirTemp("", "runnable-source-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)
	r := b.runnable
	for _, name := range append([]string{r.Entrypoint.Handler}, r.Entrypoint.Inputs...) {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("invalid build input %q", name)
		}
		from, err := generate.Confine(r.Dir(), name)
		if err != nil {
			return err
		}
		info, err := os.Stat(from)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular build input %q", name)
		}
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		to := filepath.Join(src, name)
		if err = os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(to, data, 0600); err != nil {
			return err
		}
	}
	if err = generate.GenerateForRelease(r, src, b.identity); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", filepath.Join(dir, "runnable"), "./"+generate.CommandDirectory)
	cmd.Dir = src
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "GONOPROXY=none", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("compile served Runnable: %w: %s", err, out)
	}
	return nil
}
