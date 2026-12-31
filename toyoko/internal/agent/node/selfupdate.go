package node

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// updaterName is the container that updates Toyoko. An agent can't replace its
// own container: it would be stopped halfway. The updater deletes itself when
// it succeeds, so one that has exited has failed.
const updaterName = "toyoko-update"

// settleTime is how long a new agent has to keep running before the old one is
// deleted.
const settleTime = 10 * time.Second

// Why Toyoko can't update itself. The messages are safe to show.
var (
	ErrNoContainer  = errors.New("this agent does not run in a container, so it can't update itself")
	ErrComposeFiles = errors.New("the folder that Toyoko's compose file was in is gone from this machine")
)

// Toyoko is what runs of Toyoko itself on this machine.
type Toyoko struct {
	// Containers are the ones an update replaces. Image is always the name.
	Containers []Container
	// Server means that the server is one of them.
	Server bool
}

// Updater is the state of the container that updates Toyoko.
type Updater struct {
	Running bool
	Failed  bool
	// Output is the end of what it wrote, only when it failed.
	Output string
}

// ownContainer finds this container's ID in the file Docker mounts as
// /etc/hostname, which also works with a custom hostname or the host's network.
var ownContainer = regexp.MustCompile(`/([0-9a-f]{64})/hostname /etc/hostname `)

func selfID() (string, error) {
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	match := ownContainer.FindSubmatch(mounts)
	if match == nil {
		return "", ErrNoContainer
	}
	return string(match[1]), nil
}

// Toyoko finds the containers of Toyoko itself. It returns ErrNoContainer when
// the agent runs outside Docker.
func (d *Docker) Toyoko(ctx context.Context) (Toyoko, error) {
	id, err := selfID()
	if err != nil {
		return Toyoko{}, err
	}
	self, err := d.inspect(ctx, id)
	if err != nil {
		return Toyoko{}, err
	}
	return d.toyoko(ctx, self)
}

// toyoko returns the agent's own container and, when compose started it, the
// other ones of Toyoko in that project. Whatever else is in the project is not
// Toyoko's to update.
func (d *Docker) toyoko(ctx context.Context, self container.InspectResponse) (Toyoko, error) {
	project := self.Config.Labels[ProjectLabel]
	all, err := d.Containers(ctx, project)
	if err != nil {
		return Toyoko{}, err
	}
	var found Toyoko
	for _, c := range all {
		if c.ID != self.ID && project == "" {
			continue
		}
		// The list shows an ID once the tag has moved on to a newer image.
		info, err := d.Container(ctx, c.ID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return Toyoko{}, err
		}
		c.Image = info.Image
		name := imageName(c.Image)
		if c.ID == self.ID || name == "toyoko-server" || name == "toyoko-agent" {
			found.Containers = append(found.Containers, c)
			found.Server = found.Server || name == "toyoko-server"
		}
	}
	return found, nil
}

// imageName is the last part of an image's name, without registry and tag.
func imageName(image string) string {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return ""
	}
	return path.Base(reference.Path(named))
}

// StartUpdate starts the updater. It returns ErrConflict when one is running.
func (d *Docker) StartUpdate(ctx context.Context) error {
	id, err := selfID()
	if err != nil {
		return err
	}
	self, err := d.inspect(ctx, id)
	if err != nil {
		return err
	}
	// What a failed update left. Without force Docker refuses a running one.
	if err := d.RemoveContainer(ctx, updaterName, false, false); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	host := &container.HostConfig{VolumesFrom: []string{id}} // for Docker's socket
	for _, dir := range composeDirs(self.Config.Labels) {
		if !filepath.IsAbs(dir) {
			return ErrComposeFiles
		}
		// Unlike Binds this fails when the folder is gone, instead of making one.
		host.Mounts = append(host.Mounts, mount.Mount{Type: mount.TypeBind, Source: dir, Target: dir, ReadOnly: true})
	}
	created, err := d.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: updaterName,
		Config: &container.Config{
			// The agent's own image is here for sure, and knows this command.
			Image:      self.Image,
			Entrypoint: []string{"toyoko-agent"},
			Cmd:        []string{"update", id},
			Env:        []string{"DOCKER_HOST=" + d.client.DaemonHost()},
		},
		HostConfig: host,
	})
	if cerrdefs.IsInvalidArgument(err) && len(host.Mounts) > 0 {
		return fmt.Errorf("%w: %v", ErrComposeFiles, err)
	}
	if err != nil {
		return containerErr(err, "create", updaterName)
	}
	if err := d.ContainerAction(ctx, created.ID, "start"); err != nil {
		return errors.Join(err, d.RemoveContainer(context.WithoutCancel(ctx), created.ID, true, false))
	}
	return nil
}

// Updater reports on the update that StartUpdate started, if any.
func (d *Docker) Updater(ctx context.Context) (Updater, error) {
	c, err := d.Container(ctx, updaterName)
	if errors.Is(err, ErrNotFound) {
		return Updater{}, nil
	}
	if err != nil {
		return Updater{}, err
	}
	if c.State != string(container.StateExited) && c.State != string(container.StateDead) {
		return Updater{Running: true}, nil
	}
	if c.ExitCode == 0 {
		return Updater{}, nil // about to be deleted
	}
	var lines []string
	err = d.Logs(ctx, updaterName, 20, func(line LogLine) error {
		lines = append(lines, line.Text)
		return nil
	})
	return Updater{Failed: true, Output: strings.Join(lines, "\n")}, err
}

// RemoveSelf deletes the container this runs in, which ends the process.
func (d *Docker) RemoveSelf(ctx context.Context) error {
	id, err := selfID()
	if err != nil {
		return err
	}
	return d.RemoveContainer(ctx, id, true, false)
}

// Update replaces the agent in container id, and the server next to it, by the
// newest version of their images. It runs in the updater.
func (d *Docker) Update(ctx context.Context, id string, out io.Writer) error {
	self, err := d.inspect(ctx, id)
	if err != nil {
		return err
	}
	if self.Config.Labels[ProjectLabel] == "" {
		return d.replace(ctx, self, out)
	}
	found, err := d.toyoko(ctx, self)
	if err != nil {
		return err
	}
	var services []string
	for _, c := range found.Containers {
		if !slices.Contains(services, c.Service) {
			services = append(services, c.Service)
		}
	}
	labels := self.Config.Labels
	var files []string
	for _, file := range labelList(labels, configFilesLabel) {
		files = append(files, "--file", file)
	}
	for _, file := range labelList(labels, envFileLabel) {
		files = append(files, "--env-file", file)
	}
	for _, command := range [][]string{{"pull"}, {"up", "--detach"}} {
		if err := d.compose(ctx, labels[ProjectLabel], labels[workingDirLabel], files, out, append(command, services...)...); err != nil {
			return err
		}
	}
	return nil
}

// composeDirs are the folders compose has to read to start a container again.
func composeDirs(labels map[string]string) []string {
	if labels[ProjectLabel] == "" {
		return nil
	}
	dirs := []string{labels[workingDirLabel]}
	for _, file := range append(labelList(labels, configFilesLabel), labelList(labels, envFileLabel)...) {
		if dir := filepath.Dir(file); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func labelList(labels map[string]string, label string) []string {
	return slices.DeleteFunc(strings.Split(labels[label], ","), func(value string) bool { return value == "" })
}

// replace starts a new container like old, which `docker run` made, from the
// newest version of its image. When the new one does not keep running, old
// comes back: nobody could reach the machine from Toyoko without its agent.
func (d *Docker) replace(ctx context.Context, old container.InspectResponse, out io.Writer) error {
	image, name := old.Config.Image, strings.TrimPrefix(old.Name, "/")
	// Before pulling, which can delete the old image.
	defaults, err := d.client.ImageInspect(ctx, old.Image)
	if err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("inspect image %s: %w", old.Image, err)
	}
	fmt.Fprintf(out, "Pulling %s\n", image)
	pull, err := d.client.ImagePull(ctx, image, client.ImagePullOptions{})
	if err == nil {
		err = pull.Wait(ctx)
	}
	if err != nil {
		return fmt.Errorf("pull %s: %w", image, err)
	}

	// Only what the user set: the rest comes from the new image.
	config := &container.Config{Image: image, User: old.Config.User, Env: old.Config.Env, Labels: old.Config.Labels}
	if defaults.Config != nil {
		config.Env = slices.DeleteFunc(slices.Clone(config.Env), func(env string) bool { return slices.Contains(defaults.Config.Env, env) })
	}
	networks := map[string]*network.EndpointSettings{}
	for name := range old.NetworkSettings.Networks {
		networks[name] = &network.EndpointSettings{}
	}
	created, err := d.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:             name + "-new",
		Config:           config,
		HostConfig:       old.HostConfig,
		NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: networks},
	})
	if err != nil {
		return containerErr(err, "create", name+"-new")
	}

	fmt.Fprintf(out, "Replacing %s\n", name)
	// The old one first: the server lets in only one agent per token.
	err = d.ContainerAction(ctx, old.ID, "stop")
	if err == nil {
		err = d.startAndSettle(ctx, created.ID)
	}
	if err != nil {
		fmt.Fprintf(out, "Going back to the old version\n")
		undo := context.WithoutCancel(ctx)
		return errors.Join(err, d.RemoveContainer(undo, created.ID, true, false), d.ContainerAction(undo, old.ID, "start"))
	}
	if err := d.RemoveContainer(ctx, old.ID, false, false); err != nil {
		return err
	}
	_, err = d.client.ContainerRename(ctx, created.ID, client.ContainerRenameOptions{NewName: name})
	return containerErr(err, "rename", created.ID)
}

func (d *Docker) startAndSettle(ctx context.Context, id string) error {
	if err := d.ContainerAction(ctx, id, "start"); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(settleTime):
	}
	c, err := d.Container(ctx, id)
	if err != nil {
		return err
	}
	if c.State != string(container.StateRunning) || c.RestartCount > 0 {
		var last string
		// Best effort: the reason below is true without it.
		_ = d.Logs(ctx, id, 1, func(line LogLine) error { last = line.Text; return nil })
		return fmt.Errorf("the new version stopped right after it started: %s", last)
	}
	return nil
}
