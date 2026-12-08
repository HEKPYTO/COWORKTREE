package gitx

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode"
)

type Repo struct {
	Dir string
	Env []string
}

func New(dir string) Repo {
	return Repo{Dir: dir}
}

type Version struct {
	Major int
	Minor int
	Patch int
}

func ParseVersionOutput(out string) (Version, error) {
	fields := strings.Fields(out)
	for i, f := range fields {
		if f != "version" || i+1 >= len(fields) {
			continue
		}
		parts := strings.Split(fields[i+1], ".")
		nums := []int{0, 0, 0}
		valid := true
		for j, p := range parts {
			if j > 2 {
				break
			}
			digits := ""
			for _, r := range p {
				if unicode.IsDigit(r) {
					digits += string(r)
				} else {
					break
				}
			}
			if digits == "" {
				if j == 0 {
					valid = false
				}
				break
			}
			nums[j], _ = strconv.Atoi(digits)
		}
		if valid {
			return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
		}
	}
	return Version{}, fmt.Errorf("no git version in %q", out)
}

func SupportsSeed(v Version) bool {
	if v.Major > 2 {
		return true
	}
	if v.Major == 2 && v.Minor > 36 {
		return true
	}
	return v.Major == 2 && v.Minor == 36
}

func (r Repo) dir() string {
	if r.Dir == "" {
		return "."
	}
	return r.Dir
}

func (r Repo) cmd(ctx context.Context, args ...string) *exec.Cmd {
	full := append([]string{"-C", r.dir()}, args...)
	c := exec.CommandContext(ctx, "git", full...)
	c.Env = append(os.Environ(), r.Env...)
	return c
}

func (r Repo) Run(ctx context.Context, args ...string) error {
	c := r.cmd(ctx, args...)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (r Repo) RunWithInput(ctx context.Context, input []byte, args ...string) error {
	c := r.cmd(ctx, args...)
	c.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (r Repo) Output(ctx context.Context, args ...string) ([]byte, error) {
	c := r.cmd(ctx, args...)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return out, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func (r Repo) Version(ctx context.Context) (Version, error) {
	out, err := r.Output(ctx, "version")
	if err != nil {
		return Version{}, err
	}
	return ParseVersionOutput(string(out))
}

func (r Repo) OutputWithInput(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	c := r.cmd(ctx, args...)
	c.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return out, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
