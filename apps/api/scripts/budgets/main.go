// Command budgets builds the image and fails if it breaks a budget from
// plans/005-rewrite-api-in-go.md. It needs Docker on Linux, and the test
// database from apps/api/compose.test.yml.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	image     = "dashchecker-api:budgets"
	container = "dashchecker-budgets"
	server    = "postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434/"
	database  = "budgets"
	port      = "18080"
	address   = "http://127.0.0.1:" + port

	requests    = 10_000
	concurrency = 20
	megabyte    = 1e6
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		if _, err := docker("build", "--quiet", "--tag", image, "--file", "Dockerfile", "../.."); err != nil {
			return err
		}
	} else if _, err := docker("tag", os.Args[1], image); err != nil {
		return err
	}
	unpacked, compressed, err := imageSize()
	if err != nil {
		return err
	}

	if err := createDatabase(); err != nil {
		return err
	}
	defer dropDatabase()
	defer remove()
	settings, err := environment()
	if err != nil {
		return err
	}
	if err := startContainer(settings); err != nil {
		return err
	}
	process, err := docker("inspect", "--format", "{{.State.Pid}}", container)
	if err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	idle, _, err := memory(process)
	if err != nil {
		return err
	}
	before, err := cpu(process)
	if err != nil {
		return err
	}
	if err := load(); err != nil {
		return err
	}
	after, err := cpu(process)
	if err != nil {
		return err
	}
	_, peak, err := memory(process)
	if err != nil {
		return err
	}
	started, err := startTime(settings)
	if err != nil {
		return err
	}

	broken := false
	report := func(name, unit string, value, budget float64, enforced bool) {
		result := "ok"
		if value > budget {
			result = "over, not enforced"
			if enforced {
				result, broken = "OVER BUDGET", true
			}
		}
		fmt.Printf("%-28s %8.2f %-3s budget %6.2f  %s\n", name, value, unit, budget, result)
	}
	report("Image, unpacked", "MB", unpacked/megabyte, 30, true)
	report("Image, compressed", "MB", compressed/megabyte, 12, true)
	report("Memory, idle", "MB", idle/megabyte, 20, true)
	report("Memory, peak under load", "MB", peak/megabyte, 48, true)
	// Shared machines are too uneven to fail a build on speed.
	report("Start to first response", "s", started.Seconds(), 0.1, false)
	report("CPU per 1,000 requests", "s", (after-before).Seconds()/(requests/1000), 0.15, false)
	if broken {
		return errors.New("a budget was broken")
	}
	return nil
}

// imageSize measures the files, because Docker reports sizes differently
// depending on how it stores images.
func imageSize() (unpacked, compressed float64, err error) {
	id, err := docker("create", image)
	if err != nil {
		return 0, 0, err
	}
	defer docker("rm", id)
	export := exec.Command("docker", "export", id)
	output, err := export.StdoutPipe()
	if err != nil {
		return 0, 0, err
	}
	if err := export.Start(); err != nil {
		return 0, 0, err
	}
	var small counter
	zipped := gzip.NewWriter(&small)
	size, err := io.Copy(zipped, output)
	if err := errors.Join(err, zipped.Close(), export.Wait()); err != nil {
		return 0, 0, err
	}
	return float64(size), float64(small), nil
}

type counter int64

func (c *counter) Write(content []byte) (int, error) {
	*c += counter(len(content))
	return len(content), nil
}

func environment() ([]string, error) {
	keys := map[string]string{}
	for index, name := range []string{
		"VOUCHER_MASTER_KEY_BASE64", "VOUCHER_FINGERPRINT_KEY_BASE64",
		"SESSION_FINGERPRINT_KEY_BASE64", "INTERNAL_ENROLLMENT_FINGERPRINT_KEY_BASE64",
		"AGENT_PHONE_ENCRYPTION_KEY_BASE64", "AGENT_PHONE_FINGERPRINT_KEY_BASE64",
		"OTP_FINGERPRINT_KEY_BASE64", "ORDER_CONTACT_ENCRYPTION_KEY_BASE64",
		"ORDER_CONTACT_FINGERPRINT_KEY_BASE64",
	} {
		keys[name] = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{byte(index + 1)}, 32))
	}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	return []string{
		"APP_ENV=production",
		"PORT=" + port,
		"DATABASE_URL=" + server + database,
		"DASHCHECKER_CRYPTO_KEYS_JSON=" + string(encoded),
		"DASHCHECKER_STOREFRONT_URL=https://shop.example.com",
		"DASHCHECKER_WEB_APP_SECRET=" + strings.Repeat("budgets-only-", 3),
		"PAYSTACK_MODE=live",
		"PAYSTACK_SECRET_KEY=" + "sk_live_" + "budgets-only",
		"PAYSTACK_GUEST_EMAIL_DOMAIN=guests.example.com",
		"INTERNAL_AUTH_RP_NAME=Budgets",
		"INTERNAL_AUTH_RP_ID=example.com",
		"INTERNAL_AUTH_ORIGIN=https://admin.example.com",
	}, nil
}

func startContainer(settings []string) error {
	remove()
	arguments := []string{
		"run", "--detach", "--name", container, "--network", "host",
		// The same limits as compose.yml.
		"--memory", "64m", "--memory-swap", "64m", "--pids-limit", "128",
		"--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
	}
	for _, setting := range settings {
		arguments = append(arguments, "--env", setting)
	}
	if _, err := docker(append(arguments, image)...); err != nil {
		return err
	}
	if err := ready(); err != nil {
		logs, _ := exec.Command("docker", "logs", container).CombinedOutput()
		return fmt.Errorf("%w:\n%s", err, logs)
	}
	return nil
}

// startTime runs the image's binary directly. Docker adds about 100 ms of its
// own, which says nothing about the service.
func startTime(settings []string) (time.Duration, error) {
	directory, err := os.MkdirTemp("", "budgets-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(directory)
	binary := filepath.Join(directory, "dashchecker")
	if _, err := docker("cp", container+":/dashchecker", binary); err != nil {
		return 0, err
	}
	remove()
	command := exec.Command(binary, "serve")
	command.Env = settings
	began := time.Now()
	if err := command.Start(); err != nil {
		return 0, err
	}
	err = ready()
	took := time.Since(began)
	return took, errors.Join(err, command.Process.Signal(syscall.SIGTERM), command.Wait())
}

func ready() error {
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		response, err := http.Get(address + "/health/ready")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(time.Millisecond)
	}
	return errors.New("the service did not start")
}

func load() error {
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: concurrency}}
	var next, failed atomic.Int64
	var group sync.WaitGroup
	for range concurrency {
		group.Go(func() {
			for next.Add(1) <= requests {
				response, err := client.Get(address + "/v1/catalog/products")
				if err != nil {
					failed.Add(1)
					continue
				}
				body, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil || response.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("WASSCE")) {
					failed.Add(1)
				}
			}
		})
	}
	group.Wait()
	if failed.Load() > 0 {
		return fmt.Errorf("%d of %d requests failed", failed.Load(), requests)
	}
	return nil
}

// memory returns what the process uses now, and the most it ever used.
func memory(process string) (now, peak float64, err error) {
	status, err := os.ReadFile("/proc/" + process + "/status")
	if err != nil {
		return 0, 0, err
	}
	for line := range strings.Lines(string(status)) {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			continue
		}
		kilobytes, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return 0, 0, err
		}
		switch fields[0] {
		case "VmRSS:":
			now = kilobytes * 1024
		case "VmHWM:":
			peak = kilobytes * 1024
		}
	}
	if now == 0 || peak == 0 {
		return 0, 0, errors.New("the process reported no memory use")
	}
	return now, peak, nil
}

func cpu(process string) (time.Duration, error) {
	stat, err := os.ReadFile("/proc/" + process + "/stat")
	if err != nil {
		return 0, err
	}
	// The name in brackets may hold spaces; user and system time follow it.
	_, rest, _ := strings.Cut(string(stat), ") ")
	fields := strings.Fields(rest)
	if len(fields) < 13 {
		return 0, errors.New("unexpected /proc stat")
	}
	user, first := strconv.Atoi(fields[11])
	system, second := strconv.Atoi(fields[12])
	return time.Duration(user+system) * 10 * time.Millisecond, errors.Join(first, second)
}

func createDatabase() error {
	dropDatabase()
	if err := sql("postgres", "CREATE DATABASE "+database); err != nil {
		return err
	}
	for _, command := range []string{"migrate", "seed"} {
		if _, err := docker("run", "--rm", "--network", "host",
			"--env", "DATABASE_URL="+server+database, image, command); err != nil {
			return err
		}
	}
	return sql(database, "UPDATE product SET status = 'ACTIVE'")
}

func dropDatabase() {
	if err := sql("postgres", "DROP DATABASE IF EXISTS "+database+" WITH (FORCE)"); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func remove() { _ = exec.Command("docker", "rm", "--force", container).Run() }

func sql(name, statement string) error {
	_, err := docker("compose", "-f", "compose.test.yml", "-p", "dashchecker-api-test",
		"exec", "-T", "postgres", "psql", "-qU", "dashchecker_test", "-d", name, "-c", statement)
	return err
}

func docker(arguments ...string) (string, error) {
	var problem bytes.Buffer
	command := exec.Command("docker", arguments...)
	command.Stderr = &problem
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w\n%s", arguments[0], err, problem.String())
	}
	return strings.TrimSpace(string(output)), nil
}
