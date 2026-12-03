package vire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gofrs/flock"
)

const resourceDockerLabel = "vire.review-resource"
const resourceOwnerFile = ".vire-owner"

type reviewResource struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Phase      string `json:"phase"`
	DockerHost string `json:"dockerHost,omitempty"`
	DockerID   string `json:"dockerId,omitempty"`
}

func (r reviewResource) dockerName() string { return "vire-review-" + r.ID }

func (h reviewHub) resourceDirectory(tree, resource string) string {
	return filepath.Join(h.cleanupDir(tree), "resources", resource)
}

func (h reviewHub) resourceCommand(ctx context.Context, s store, action, kind, label, id string, in io.Reader, out io.Writer) error {
	location := make(reviewLocations).forStore(s)
	registered, err := h.registeredReview(reviewRouteID(s))
	if err == nil {
		location = make(reviewLocations).forStore(registered)
	} else if action == "prepare" || action == "run" {
		return errors.New("open the saved Vire review before managing its resources")
	}
	if location.checkout == location.root || filepath.Clean(s.repo.checkout) != location.checkout {
		return errors.New("run this command from the linked worktree used for the review")
	}
	if action == "run" {
		var args []string
		if err := decode(io.LimitReader(in, 64<<10), &args); err != nil {
			return fmt.Errorf("read process arguments: %w", err)
		}
		return h.runReviewProcess(ctx, s, location, label, args, out)
	}
	tree := location.id()
	lock, err := h.lockWorktreeCleanup(ctx, tree)
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := h.readCleanupState(tree)
	if err != nil {
		return err
	}
	switch action {
	case "list":
		return encode(out, state.Resources)
	case "prepare":
		if !slices.Contains([]string{"scratch", "docker-container", "docker-volume", "manual"}, kind) {
			return errors.New("choose --kind scratch, docker-container, docker-volume, or manual")
		}
		resource, err := h.prepareReviewResource(ctx, s, location, state, kind, label)
		if err != nil {
			return err
		}
		output := map[string]string{"id": resource.ID}
		if kind == "scratch" {
			output["path"] = h.resourceDirectory(tree, resource.ID)
		} else if resource.DockerHost != "" {
			output["name"] = resource.dockerName()
			output["label"] = resourceDockerLabel + "=" + resource.ID
			output["host"] = resource.DockerHost
		}
		return encode(out, output)
	case "ready", "cancel", "finish":
		index := slices.IndexFunc(state.Resources, func(r reviewResource) bool { return r.ID == id })
		if index < 0 {
			return errors.New("no resource with that ID belongs to this worktree")
		}
		resource := &state.Resources[index]
		if action == "finish" {
			if resource.Kind != "manual" {
				return errors.New("finish is for a manual resource after you clean it up")
			}
			state.Resources = slices.Delete(state.Resources, index, index+1)
		} else if action == "cancel" {
			if resource.Phase != "creating" || resource.Kind == "process" {
				return errors.New("cancel is for a scratch directory or Docker resource still being set up")
			}
			if resource.DockerHost != "" {
				identity, err := inspectReviewDockerResource(ctx, *resource)
				if err != nil {
					return err
				}
				if identity != "" {
					return errors.New("this Docker resource exists. Finish registering it with ready so Vire can clean it up")
				}
			} else {
				dir := h.resourceDirectory(tree, resource.ID)
				if err := ownedResourceDirectory(dir, resource.ID); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				entries, err := os.ReadDir(dir)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				if len(entries) > 1 || len(entries) == 1 && entries[0].Name() != resourceOwnerFile {
					return errors.New("this scratch directory has contents. Finish registering it with ready so Vire can clean it up")
				}
				if err := os.RemoveAll(dir); err != nil {
					return err
				}
			}
			state.Resources = slices.Delete(state.Resources, index, index+1)
		} else {
			if resource.Phase != "creating" || resource.Kind == "process" {
				return errors.New("this resource is not waiting for setup")
			}
			if resource.DockerHost != "" {
				dockerID, err := inspectReviewDockerResource(ctx, *resource)
				if err != nil {
					return err
				}
				if dockerID == "" {
					return errors.New("create the resource with its assigned Docker name and label first")
				}
				resource.DockerID = dockerID
			}
			resource.Phase = "ready"
		}
		return h.saveCleanupState(tree, state)
	default:
		return errors.New("use vire resource prepare, ready, cancel, run, list, or finish")
	}
}

func (h reviewHub) prepareReviewResource(ctx context.Context, s store, location reviewLocation, state cleanupState, kind, label string) (reviewResource, error) {
	label = strings.TrimSpace(label)
	if label == "" || len(label) > 160 || strings.ContainsFunc(label, unicode.IsControl) {
		return reviewResource{}, errors.New("give the resource a short label")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "review.json")); err != nil {
		return reviewResource{}, errors.New("save the Vire review before creating its test resources")
	}
	current := make(reviewLocations).forStore(s)
	if current != location {
		return reviewResource{}, errReviewDeletionChanged
	}
	if state.RemovalStamp != "" {
		state.Resources = slices.DeleteFunc(slices.Clone(state.Resources), func(r reviewResource) bool { return r.Phase == "done" })
	}
	resource := reviewResource{ID: token()[:16], Kind: kind, Label: label, Phase: "creating"}
	if kind == "manual" {
		resource.Phase = "ready"
	}
	if strings.HasPrefix(kind, "docker-") {
		host, err := localDockerEndpoint(ctx)
		if err != nil {
			return reviewResource{}, err
		}
		resource.DockerHost = host
	}
	if kind == "scratch" || kind == "process" {
		dir := h.resourceDirectory(location.id(), resource.ID)
		if err := writeAtomic(filepath.Join(dir, resourceOwnerFile), []byte(resource.ID)); err != nil {
			return reviewResource{}, err
		}
	}
	state.Resources = append(state.Resources, resource)
	state.RemovalStamp = ""
	if err := h.saveCleanupState(location.id(), state); err != nil {
		return reviewResource{}, err
	}
	return resource, nil
}

func localDockerEndpoint(ctx context.Context) (string, error) {
	host := os.Getenv("DOCKER_HOST")
	if host == "" || os.Getenv("DOCKER_CONTEXT") != "" {
		output, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", `{{(index .Endpoints "docker").Host}}`).Output()
		if err != nil {
			return "", fmt.Errorf("read the local Docker endpoint: %w", err)
		}
		host = strings.TrimSpace(string(output))
	}
	if !isLocalDockerEndpoint(host) {
		return "", errors.New("review cleanup requires a local Docker socket")
	}
	return host, nil
}

func isLocalDockerEndpoint(host string) bool {
	return strings.HasPrefix(host, "unix:///") || strings.HasPrefix(host, "npipe:////./pipe/")
}

func reviewDocker(ctx context.Context, host string, args ...string) ([]byte, error) {
	if !isLocalDockerEndpoint(host) {
		return nil, errors.New("the saved Docker endpoint is not local")
	}
	cmd := exec.CommandContext(ctx, "docker", append([]string{"--host", host}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "DOCKER_CONTEXT=") || strings.HasPrefix(entry, "DOCKER_HOST=")
	})
	return cmd.CombinedOutput()
}

func inspectReviewDockerResource(ctx context.Context, r reviewResource) (string, error) {
	kind := strings.TrimPrefix(r.Kind, "docker-")
	if kind != "container" && kind != "volume" || !hexID(r.ID, 16) {
		return "", errors.New("invalid saved Docker resource")
	}
	output, err := reviewDocker(ctx, r.DockerHost, kind, "inspect", r.dockerName())
	if err != nil {
		message := strings.ToLower(string(output))
		if strings.Contains(message, "no such "+kind+": "+r.dockerName()) ||
			kind == "volume" && strings.Contains(message, "get "+r.dockerName()+": no such volume") {
			return "", nil
		}
		return "", fmt.Errorf("inspect Docker %s: %w %s", kind, err, strings.TrimSpace(string(output)))
	}
	var result []struct {
		ID, CreatedAt string
		Labels        map[string]string
		Config        struct{ Labels map[string]string }
	}
	if json.Unmarshal(output, &result) != nil || len(result) != 1 {
		return "", errors.New("Docker did not return this resource")
	}
	item := result[0]
	labels, identity := item.Labels, item.CreatedAt
	if kind == "container" {
		labels, identity = item.Config.Labels, item.ID
	}
	if labels[resourceDockerLabel] != r.ID || identity == "" || r.DockerID != "" && r.DockerID != identity {
		return "", errors.New("the Docker resource no longer belongs to this review")
	}
	return identity, nil
}

func (h reviewHub) cleanReviewResources(ctx context.Context, tree string, state *cleanupState) error {
	for _, kind := range []string{"process", "docker-container", "docker-volume", "scratch"} {
		for i := range state.Resources {
			r := &state.Resources[i]
			if r.Kind != kind || r.Phase == "done" {
				continue
			}
			if err := h.removeReviewResource(ctx, tree, *r); err != nil {
				var completed []string
				for _, resource := range state.Resources {
					if resource.Phase == "done" {
						completed = append(completed, resource.Label)
					}
				}
				message := fmt.Sprintf("Couldn’t clean up %s. %v", r.Label, err)
				if len(completed) > 0 {
					message += " Already cleaned up: " + strings.Join(completed, ", ") + "."
				}
				return cleanupBlocked(message)
			}
			r.Phase = "done"
			if err := h.saveCleanupState(tree, *state); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h reviewHub) removeReviewResource(ctx context.Context, tree string, r reviewResource) error {
	if r.Phase != "ready" || !hexID(r.ID, 16) {
		return errors.New("resource setup is incomplete")
	}
	if r.Kind == "scratch" || r.Kind == "process" {
		dir := h.resourceDirectory(tree, r.ID)
		if err := ownedResourceDirectory(dir, r.ID); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		if r.Kind == "process" {
			lock := flock.New(filepath.Join(dir, "run.lock"))
			locked, err := lock.TryLock()
			if err == nil && !locked {
				err = writeAtomic(filepath.Join(dir, "stop"), nil)
				if err == nil {
					locked, err = lock.TryLockContext(ctx, 50*time.Millisecond)
				}
			}
			lock.Close()
			if err != nil || !locked {
				return errors.New("the managed process did not stop")
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() != resourceOwnerFile {
				if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
					return err
				}
			}
		}
		return os.RemoveAll(dir)
	}
	identity, err := inspectReviewDockerResource(ctx, r)
	if err != nil || identity == "" {
		return err
	}
	kind, target := "volume", r.dockerName()
	if r.Kind == "docker-container" {
		kind, target = "container", identity
		if output, err := reviewDocker(ctx, r.DockerHost, kind, "stop", "--time", "3", target); err != nil {
			return fmt.Errorf("stop Docker container: %w %s", err, strings.TrimSpace(string(output)))
		}
	}
	if output, err := reviewDocker(ctx, r.DockerHost, kind, "rm", target); err != nil {
		return fmt.Errorf("remove Docker %s: %w %s", kind, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func ownedResourceDirectory(dir, id string) error {
	for _, path := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir), dir} {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("the review resource directory changed")
		}
	}
	marker := filepath.Join(dir, resourceOwnerFile)
	info, err := os.Lstat(marker)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("the review resource ownership marker changed")
	}
	owner, err := os.ReadFile(marker)
	if err != nil || string(owner) != id {
		return errors.New("the review resource ownership marker changed")
	}
	return nil
}

func (h reviewHub) runReviewProcess(ctx context.Context, s store, location reviewLocation, label string, args []string, out io.Writer) error {
	if runtime.GOOS == "windows" {
		return errors.New("use a managed Docker container for review servers on Windows")
	}
	if len(args) == 0 || args[0] == "" {
		return errors.New("provide a JSON array with an executable and its arguments")
	}
	tree := location.id()
	lock, err := h.lockWorktreeCleanup(ctx, tree)
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := h.readCleanupState(tree)
	if err != nil {
		return err
	}
	r, err := h.prepareReviewResource(ctx, s, location, state, "process", label)
	if err != nil {
		return err
	}
	dir := h.resourceDirectory(tree, r.ID)
	running := flock.New(filepath.Join(dir, "run.lock"))
	if err := running.Lock(); err != nil {
		return err
	}
	defer running.Close()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = location.checkout, out, out
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		_ = h.saveCleanupState(tree, state)
		return err
	}
	cmd.Env = append(os.Environ(), "VIRE_DATA_DIR="+data)
	configureProcess(cmd, false)
	cmd.Cancel = func() error { return stopProcess(cmd) }
	if err := cmd.Start(); err != nil {
		_ = h.saveCleanupState(tree, state)
		return err
	}
	r.Phase = "ready"
	state.Resources = append(state.Resources, r)
	state.RemovalStamp = ""
	if err := h.saveCleanupState(tree, state); err != nil {
		_ = stopProcess(cmd)
		_ = cmd.Wait()
		return err
	}
	if err := lock.Unlock(); err != nil {
		_ = stopProcess(cmd)
		_ = cmd.Wait()
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			_ = stopProcess(cmd)
			return err
		case <-ticker.C:
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				_ = stopProcess(cmd)
				<-done
				return nil
			}
		}
	}
}
