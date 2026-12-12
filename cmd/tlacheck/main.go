// tlacheck runs TLC over every .cfg under the specs directory in tlc.yaml.
// A <Module>.<name>.fails.cfg must find a violation; every other config must pass.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const jarURL = "https://github.com/tlaplus/tlaplus/releases/download/%s/tla2tools.jar"

type config struct {
	Jar struct {
		Version string `yaml:"version"`
		SHA256  string `yaml:"sha256"`
		Cache   string `yaml:"cache"`
	} `yaml:"jar"`
	Specs string   `yaml:"specs"`
	Flags []string `yaml:"flags"`
}

var (
	violatedRe  = regexp.MustCompile(`^Error: (Invariant|Property|Action property) .*`)
	distinctRe  = regexp.MustCompile(`([\d,]+) distinct states found`)
	generatedRe = regexp.MustCompile(`^[\d,]+ states generated`)
)

func main() {
	cfgPath := flag.String("config", "tlc.yaml", "runner config")
	verbose := flag.Bool("v", false, "print TLC's full output for every config")
	flag.Parse()
	if err := run(*cfgPath, *verbose); err != nil {
		fmt.Fprintf(os.Stderr, "tlacheck: %v\n", err)
		os.Exit(1)
	}
}

func run(cfgPath string, verbose bool) error {
	c, err := load(cfgPath)
	if err != nil {
		return err
	}
	jar, err := ensureJar(c)
	if err != nil {
		return err
	}
	cfgs, err := findConfigs(c.Specs)
	if err != nil {
		return err
	}
	if len(cfgs) == 0 {
		return fmt.Errorf("no .cfg files under %s", c.Specs)
	}

	failed := 0
	for _, cfg := range cfgs {
		if err := checkOne(jar, c.Flags, cfg, verbose); err != nil {
			fmt.Printf("FAIL %s: %v\n", cfg, err)
			failed++
		}
	}
	fmt.Printf("\n%d checked, %d failed\n", len(cfgs), failed)
	if failed > 0 {
		return errors.New("model check failed")
	}
	return nil
}

func load(path string) (*config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &config{}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.Jar.Version == "" || c.Jar.SHA256 == "" {
		return nil, fmt.Errorf("%s: jar.version and jar.sha256 are both required", path)
	}
	if c.Specs == "" {
		c.Specs = "examples"
	}
	if c.Jar.Cache == "" {
		c.Jar.Cache = ".tlc-cache"
	}
	return c, nil
}

// Downloads the jar on first use, then checks its SHA-256 on every run.
func ensureJar(c *config) (string, error) {
	path := filepath.Join(c.Jar.Cache, "tla2tools-"+c.Jar.Version+".jar")
	if _, err := os.Stat(path); err != nil {
		if err := os.MkdirAll(c.Jar.Cache, 0o755); err != nil {
			return "", err
		}
		url := fmt.Sprintf(jarURL, c.Jar.Version)
		fmt.Printf("fetching %s\n", url)
		if err := download(url, path); err != nil {
			return "", err
		}
	}
	sum, err := sha256File(path)
	if err != nil {
		return "", err
	}
	if sum != c.Jar.SHA256 {
		return "", fmt.Errorf("%s: sha256 is %s, want %s", path, sum, c.Jar.SHA256)
	}
	return path, nil
}

func download(url, dest string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), "jar-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func findConfigs(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".cfg") {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func checkOne(jar string, flags []string, cfgPath string, verbose bool) error {
	base := filepath.Base(cfgPath)
	module := strings.SplitN(base, ".", 2)[0]
	spec := filepath.Join(filepath.Dir(cfgPath), module+".tla")
	if _, err := os.Stat(spec); err != nil {
		return fmt.Errorf("no %s.tla beside it", module)
	}
	meta, err := os.MkdirTemp("", "tlc-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(meta)

	args := append([]string{"-XX:+UseParallelGC", "-cp", jar, "tlc2.TLC", "-config", cfgPath}, flags...)
	args = append(args, "-metadir", meta, spec)
	out, code := runJava(args)

	// TLC exits 12 or 13 when a model violates an invariant or a property.
	wantFail := strings.HasSuffix(base, ".fails.cfg")
	switch {
	case wantFail && (code == 12 || code == 13):
		fmt.Printf("ok   %s\n     %s\n", cfgPath, firstLine(violatedRe, out, "violation found, as expected"))
		if t := trace(out); t != "" {
			fmt.Println(indent(t))
		}
	case wantFail:
		fmt.Print(out)
		return fmt.Errorf("expected a violation, TLC exited %d", code)
	case code == 0:
		fmt.Printf("ok   %s — no violation, %s distinct states\n", cfgPath, firstGroup(distinctRe, out, "?"))
	default:
		fmt.Print(out)
		return fmt.Errorf("TLC exited %d", code)
	}
	if verbose {
		fmt.Println(indent(out))
	}
	return nil
}

func runJava(args []string) (string, int) {
	out, err := exec.Command("java", args...).CombinedOutput()
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		return string(out), ee.ExitCode()
	case err != nil:
		return string(out) + err.Error(), -1
	}
	return string(out), 0
}

// The counterexample: the states TLC prints between the error and its final state count.
func trace(out string) string {
	lines := strings.Split(out, "\n")
	start, end := -1, len(lines)
	for i, l := range lines {
		if start < 0 && strings.HasPrefix(l, "Error: The behavior up to this point is:") {
			start = i + 1
			continue
		}
		if start >= 0 && generatedRe.MatchString(l) {
			end = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[start:end], "\n"))
}

func firstLine(re *regexp.Regexp, out, fallback string) string {
	for _, l := range strings.Split(out, "\n") {
		if re.MatchString(l) {
			return strings.TrimPrefix(l, "Error: ")
		}
	}
	return fallback
}

func firstGroup(re *regexp.Regexp, out, fallback string) string {
	if m := re.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return fallback
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "     " + l
		}
	}
	return strings.Join(lines, "\n")
}
