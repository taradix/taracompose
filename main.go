// Command taracompose runs docker compose with the taradix deploy policy.
//
// It fingerprints the git-tracked files each service mounts and labels the
// service with that fingerprint, so docker compose up recreates exactly the
// services whose files changed, besides those whose image or definition did.
// It also sets IMAGE_TAG to the checked-out commit, the tag CI gave its images.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

// version is set at build time by GoReleaser.
var version = "dev"

const usage = `Usage:
  taracompose plan                List the services up would recreate because their files changed.
  taracompose up [up flags...]    Pull, run docker compose up with each service's fingerprint,
                                  remove the project's unused images older than a week, and list the services.
  taracompose version             Print the version.
  taracompose <command> [args...] Run any other docker compose command, with each service's fingerprint.

Run it in the project directory. It reads COMPOSE_FILE and .env like docker compose,
refuses a .env that others than its owner can access, and sets IMAGE_TAG to the checked-out commit unless the environment sets it.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "plan":
		err = runPlan(context.Background())
	case "up":
		err = runUp(context.Background(), os.Args[2:])
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = runCompose(context.Background(), os.Args[1:])
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// docker compose already printed why.
		os.Exit(exitErr.ExitCode())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "taracompose: %v\n", err)
		os.Exit(1)
	}
}

// open sets IMAGE_TAG and loads the project in the working directory.
func open(ctx context.Context) (string, *types.Project, []string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", nil, nil, err
	}
	if err := checkEnvFile(dir); err != nil {
		return "", nil, nil, err
	}
	if err := setImageTag(dir); err != nil {
		return "", nil, nil, err
	}
	project, files, err := loadProject(ctx, dir)
	return dir, project, files, err
}

// checkEnvFile refuses a .env in dir that others than its owner can read or
// write, like ssh refuses such a private key. A missing .env is fine.
func checkEnvFile(dir string) error {
	info, err := os.Stat(filepath.Join(dir, ".env"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf(".env has mode %04o, run chmod 600 .env", perm)
	}
	return nil
}

// setImageTag sets IMAGE_TAG to the commit checked out in dir, unless the
// environment already sets it.
func setImageTag(dir string) error {
	if _, ok := os.LookupEnv("IMAGE_TAG"); ok {
		return nil
	}
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return os.Setenv("IMAGE_TAG", strings.TrimSpace(string(out)))
}

// withOverride writes the fingerprint override of the project, and returns
// the compose files with it last, and a function that removes it.
func withOverride(project *types.Project, files []string) ([]string, func(), error) {
	hashes, err := fingerprints(project)
	if err != nil {
		return nil, nil, err
	}
	override, err := writeOverride(hashes)
	if err != nil {
		return nil, nil, err
	}
	return append(files, override), func() { os.Remove(override) }, nil
}

func runPlan(ctx context.Context) error {
	dir, project, files, err := open(ctx)
	if err != nil {
		return err
	}
	wanted, err := fingerprints(project)
	if err != nil {
		return err
	}
	running, err := runningHashes(dir, files)
	if err != nil {
		return err
	}
	changes := plan(wanted, running)
	if len(changes) == 0 {
		fmt.Println("No service would be recreated because of its files.")
		return nil
	}
	for _, c := range changes {
		fmt.Printf("%s: %s\n", c.Service, c.Reason)
	}
	return nil
}

func runUp(ctx context.Context, upArgs []string) error {
	dir, project, files, err := open(ctx)
	if err != nil {
		return err
	}
	labelled, remove, err := withOverride(project, files)
	if err != nil {
		return err
	}
	defer remove()

	if err := run(ctx, dir, upSteps(files, labelled, upArgs)); err != nil {
		return err
	}
	if err := pruneImages(ctx, dir, projectImages(project), time.Now()); err != nil {
		return err
	}
	return run(ctx, dir, [][]string{composeArgs(files, "ps")})
}

// upSteps returns the docker commands that pull and start the project.
func upSteps(files, labelled, upArgs []string) [][]string {
	return [][]string{
		composeArgs(files, "pull", "--quiet"),
		composeArgs(labelled, append([]string{"up"}, upArgs...)...),
	}
}

// runCompose runs a docker compose command with the fingerprints, so
// commands that create containers, like run, label them as up does.
func runCompose(ctx context.Context, args []string) error {
	dir, project, files, err := open(ctx)
	if err != nil {
		return err
	}
	labelled, remove, err := withOverride(project, files)
	if err != nil {
		return err
	}
	defer remove()
	return run(ctx, dir, [][]string{composeArgs(labelled, args...)})
}

// run runs each docker command in dir, and stops at the first that fails.
func run(ctx context.Context, dir string, steps [][]string) error {
	for _, args := range steps {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Dir = dir
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}
