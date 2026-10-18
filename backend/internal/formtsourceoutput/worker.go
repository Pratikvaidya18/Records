package formtsourceoutput

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const WorkerTimeout = 300 * time.Second
const CompilerPin = "7e98d4f39f9c63d869aa42f3fba4cdaf5987532444acdf076f37c037c450e97d"
const AdapterPin = CompilerPin
const NativePin = "e27b1d3477230b7d3c3a30a4ed76fcded9a7e2d83838304882d508b9561bdaf7"

var workerRoot = os.Getenv("RECORDS_FORM_T_SOURCE_OUTPUT_WORKER_ROOT")
var python = os.Getenv("RECORDS_FORM_T_SOURCE_OUTPUT_PYTHON")

const workerPinsSHA = "PENDING_SOURCE_WORKER_FREEZE"

type ProcessRunner struct{}

func (ProcessRunner) WorkerPin() string { return workerPinsSHA }
func verifyWorker() error {
	if !filepath.IsAbs(workerRoot) || !filepath.IsAbs(python) {
		return errors.New("pinned external worker and Python runtime are not configured")
	}
	b, e := os.ReadFile(filepath.Join(workerRoot, "WORKER_PINS.json"))
	if e != nil {
		return e
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != workerPinsSHA {
		return errors.New("worker pin changed")
	}
	var pins map[string]string
	if json.Unmarshal(b, &pins) != nil || len(pins) != 8 {
		return errors.New("worker pin shape")
	}
	for _, name := range []string{"run_worker.py", "author_workbooks.mjs", "readback_workbooks.mjs", "preserve_template_package.py", "sanitize_derivative_metadata.py", "verify_pdf_structure.py", "validate_saved.py", "DEPENDENCY_PINS.json"} {
		data, e := os.ReadFile(filepath.Join(workerRoot, name))
		if e != nil {
			return e
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != pins[name] {
			return errors.New("worker source changed")
		}
	}
	data, e := os.ReadFile(python)
	if e != nil {
		return e
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != "fa67443527ed9647f760d807e2a38f26340757123e643c4639cf273ed15d5ea7" {
		return errors.New("python runtime changed")
	}
	return nil
}
func (ProcessRunner) Check(parent context.Context) error {
	if e := verifyWorker(); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	return process(ctx, []string{"--check-pins"}, nil)
}
func (ProcessRunner) Run(ctx context.Context, dir string, capture CapturedSource) error {
	if e := verifyWorker(); e != nil {
		return e
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		return errors.New("empty trusted job directory required")
	}
	if e = os.WriteFile(filepath.Join(dir, "source_envelope.json"), capture.EnvelopeBytes(), 0600); e != nil {
		return e
	}
	h := sha256.Sum256([]byte(capture.CurrentnessReference()))
	return process(ctx, []string{"--job-dir", dir, "--expected-envelope-sha256", capture.EnvelopeSHA256(), "--currentness-reference-sha256", hex.EncodeToString(h[:])}, nil)
}
func process(ctx context.Context, args []string, log io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	argv := append([]string{filepath.Join(workerRoot, "run_worker.py")}, args...)
	cmd := exec.Command(python, argv...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "PYTHONDONTWRITEBYTECODE=1"}
	cmd.Stdout = log
	cmd.Stderr = log
	// Only this newly spawned group is terminated; no host-wide process or security changes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if e := cmd.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case e := <-done:
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return e
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return ctx.Err()
	}
}
