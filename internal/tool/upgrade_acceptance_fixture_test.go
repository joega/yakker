package tool

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// The test executable supplies the desktop IPC adapter only inside the private
// acceptance PATH. No installed Omarchy command or live shell is ever called.
func TestMain(m *testing.M) {
	name := filepath.Base(os.Args[0])
	if name == "omarchy" || name == "omarchy-shell" || name == "systemctl" {
		request, err := http.NewRequest(http.MethodPost, os.Getenv("YAKKER_ACCEPTANCE_RPC"), strings.NewReader(string(mustJSON(acceptanceCall{name, os.Args[1:]}))))
		if err == nil {
			request.Header.Set("X-Yakker-Acceptance", os.Getenv("YAKKER_ACCEPTANCE_TOKEN"))
			client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil}}
			var response *http.Response
			response, err = client.Do(request)
			if err == nil {
				defer response.Body.Close()
				_, err = io.Copy(os.Stdout, io.LimitReader(response.Body, 32769))
				if response.StatusCode != http.StatusOK {
					err = errors.New("isolated desktop command failed")
				}
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func mustJSON(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

// Trust is confined to child processes. The proxy tunnels only to this local
// TLS server, preserving the updater's fixed HTTPS URLs and certificate checks.
func acceptanceHTTPS(t *testing.T, root string, routes map[string][]byte, gates ...*acceptanceGate) (string, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Yakker acceptance fixture"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{"github.com", "api.github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com"}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	ca := filepath.Join(root, "fixture-ca.pem")
	if err = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := routes["https://"+r.Host+r.URL.RequestURI()]
		if !ok || r.Method != http.MethodGet {
			http.Error(w, "unknown fixture route", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		for _, gate := range gates {
			if gate != nil && strings.HasSuffix(r.URL.Path, ".tar.gz") {
				gate.once.Do(func() {
					_, _ = w.Write(data[:1024])
					w.(http.Flusher).Flush()
					gate.pause(r.Context())
					data = data[1024:]
				})
			}
		}
		_, _ = w.Write(data)
	}))
	origin.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, port, err := net.SplitHostPort(r.Host)
		allowed := host == "github.com" || host == "api.github.com" || host == "raw.githubusercontent.com" || host == "release-assets.githubusercontent.com"
		if err != nil || port != "443" || !allowed || r.Method != http.MethodConnect {
			http.Error(w, "external network refused", http.StatusForbidden)
			return
		}
		upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
		if err != nil {
			http.Error(w, "fixture unavailable", http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		client, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer client.Close()
		_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, client); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(proxy.Close)
	return proxy.URL, ca
}

type acceptanceGate struct {
	once        sync.Once
	releaseOnce sync.Once
	reached     chan struct{}
	release     chan struct{}
}

func newAcceptanceGate(t *testing.T) *acceptanceGate {
	g := &acceptanceGate{reached: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(g.resume)
	return g
}
func (g *acceptanceGate) resume() { g.releaseOnce.Do(func() { close(g.release) }) }
func (g *acceptanceGate) pause(ctx context.Context) {
	close(g.reached)
	select {
	case <-g.release:
	case <-ctx.Done():
	}
}

type acceptanceCall struct {
	Program string
	Args    []string
}

type acceptanceController struct {
	mu     sync.Mutex
	latest map[string]any
	serial int64
	input  io.WriteCloser
	cmd    *exec.Cmd
	done   chan struct{}
	alive  atomic.Bool
}

func startAcceptanceController(ctx context.Context, target, preferences string, env []string, logs io.Writer) (*acceptanceController, error) {
	raw, err := readRegular(preferences, 16384)
	var saved struct {
		Volume int
		Muted  bool
	}
	if err != nil || json.Unmarshal(raw, &saved) != nil {
		return nil, errors.New("cannot load isolated desktop preferences")
	}
	c := &acceptanceController{done: make(chan struct{}), cmd: exec.CommandContext(ctx, filepath.Join(target, "yakker-controller"))}
	c.cmd.Env, c.cmd.Stderr = env, logs
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.input, err = c.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := c.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = c.cmd.Start(); err != nil {
		return nil, err
	}
	c.alive.Store(true)
	go func() {
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 65536), 8<<20)
		for scanner.Scan() {
			var state map[string]any
			if json.Unmarshal(scanner.Bytes(), &state) == nil {
				c.mu.Lock()
				c.latest = state
				c.mu.Unlock()
			}
		}
		_ = c.cmd.Wait()
		c.alive.Store(false)
		close(c.done)
	}()
	if _, err = c.send(ctx, map[string]any{"action": "configure", "stationId": "", "bufferMinutes": 0}); err == nil {
		_, err = c.send(ctx, map[string]any{"action": "volume", "value": saved.Volume})
	}
	if err == nil {
		_, err = c.send(ctx, map[string]any{"action": "mute", "value": saved.Muted})
	}
	if err != nil {
		c.stop()
		return nil, err
	}
	return c, nil
}

func (c *acceptanceController) snapshot() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := make(map[string]any, len(c.latest)+4)
	for key, value := range c.latest {
		state[key] = value
	}
	state["ready"] = c.alive.Load() && state["version"] != nil
	state["controllerSerial"] = state["serial"]
	if recordings, ok := state["recordings"].(map[string]any); ok {
		state["activeRecordings"] = recordings["activeCount"]
		state["recordingError"] = recordings["error"]
		if metadata, ok := recordings["metadata"].(map[string]any); ok {
			state["recordingReady"] = metadata["writable"] == true && recordings["libraryError"] == nil
		}
	}
	return state
}

func (c *acceptanceController) send(ctx context.Context, command map[string]any) (int64, error) {
	c.mu.Lock()
	c.serial++
	serial := c.serial
	command["serial"] = serial
	err := json.NewEncoder(c.input).Encode(command)
	c.mu.Unlock()
	if err != nil {
		return 0, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		state := c.snapshot()
		if value, ok := state["serial"].(float64); ok && value >= float64(serial) {
			return serial, nil
		}
		if err = updateWait(ctx, 10*time.Millisecond); err != nil {
			return 0, err
		}
	}
	return 0, errors.New("controller did not acknowledge command")
}

func (c *acceptanceController) stop() {
	_ = c.input.Close()
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
		_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
		<-c.done
	}
}

type acceptanceDesktop struct {
	stageGate       *acceptanceGate
	mu              sync.Mutex
	restartMu       sync.Mutex
	controller      *acceptanceController
	ctx             context.Context
	target          string
	root            string
	version         string
	env             []string
	logs            io.Writer
	failNew         bool
	interruptNew    bool
	swapReached     chan struct{}
	resumeRestart   chan struct{}
	restartEnded    chan struct{}
	resumeOnce      sync.Once
	startupDone     chan BackupSummary
	firstStartup    chan BackupSummary
	startupRetries  atomic.Int32
	startupOnce     sync.Once
	readyAt         time.Time
	workers         sync.WaitGroup
	restartRecorder func() error
}

func (d *acceptanceDesktop) releaseInterruptedRestart() {
	d.resumeOnce.Do(func() { close(d.resumeRestart) })
}

func (d *acceptanceDesktop) start() error {
	controller, err := startAcceptanceController(d.ctx, d.target, filepath.Join(d.root, ".config/omarchy/shell.json"), d.env, d.logs)
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.controller = controller
	if controller.snapshot()["version"] == d.version {
		d.readyAt = time.Now()
		d.startupOnce.Do(func() {
			d.workers.Add(1)
			go func() {
				defer d.workers.Done()
				first := true
				for {
					cmd := exec.CommandContext(d.ctx, filepath.Join(d.target, "yakker"), "update", "--startup-backups")
					cmd.Env, cmd.Stderr = d.env, d.logs
					raw, err := cmd.Output()
					var result BackupSummary
					if err != nil || json.Unmarshal(raw, &result) != nil {
						result.Message = "startup helper failed: " + string(raw)
					}
					if result.Retry {
						d.startupRetries.Add(1)
					}
					if first {
						d.firstStartup <- result
						first = false
					}
					if !result.Retry {
						d.startupDone <- result
						return
					}
					if updateWait(d.ctx, 100*time.Millisecond) != nil {
						return
					}
				}
			}()
		})
	}
	d.mu.Unlock()
	return nil
}

func (d *acceptanceDesktop) bridge(w http.ResponseWriter, r *http.Request) {
	var call acceptanceCall
	if json.NewDecoder(io.LimitReader(r.Body, 32768)).Decode(&call) != nil {
		http.Error(w, "invalid desktop call", http.StatusBadRequest)
		return
	}
	var err error
	if call.Program == "omarchy" && len(call.Args) == 3 && call.Args[0] == "plugin" && call.Args[1] == "validate" {
		var path string
		path, err = filepath.EvalSymlinks(call.Args[2])
		rel, e := filepath.Rel(d.root, path)
		if err != nil || e != nil || !filepath.IsLocal(rel) {
			err = errors.New("validation escaped isolated home")
		} else {
			var raw []byte
			raw, err = readRegular(filepath.Join(path, "manifest.json"), 16384)
			var manifest struct{ ID string }
			if err == nil && (json.Unmarshal(raw, &manifest) != nil || manifest.ID != "io.github.joega.yakker" && manifest.ID != betaID) {
				err = errors.New("invalid fixture manifest")
			}
			if err == nil && d.stageGate != nil {
				d.stageGate.once.Do(func() { d.stageGate.pause(d.ctx) })
			}
		}
	} else if call.Program == "omarchy" && strings.Join(call.Args, " ") == "restart shell" {
		d.restartMu.Lock()
		defer d.restartMu.Unlock()
		d.mu.Lock()
		old := d.controller
		d.mu.Unlock()
		old.stop()
		var manifest struct{ Version string }
		raw, e := os.ReadFile(filepath.Join(d.target, "manifest.json"))
		if e != nil || json.Unmarshal(raw, &manifest) != nil {
			err = errors.New("missing installed manifest")
		} else if d.failNew && manifest.Version == d.version {
			err = errors.New("simulated new controller startup failure")
		} else if d.interruptNew && manifest.Version == d.version {
			// The real updater has exchanged directories and persisted its
			// activated journal. Pause here so the test can kill that process
			// without giving it a chance to run rollback or deferred cleanup.
			close(d.swapReached)
			select {
			case <-d.resumeRestart:
				err = errors.New("isolated worker interrupted during restart")
			case <-d.ctx.Done():
				err = d.ctx.Err()
			}
			close(d.restartEnded)
		} else {
			err = d.start()
			if err == nil && manifest.Version == d.version {
				// Hold the legacy worker in its restart call until the new
				// startup helper has actually observed its transaction lock.
				select {
				case first := <-d.firstStartup:
					if !first.Retry {
						err = errors.New("startup cleanup did not wait for the legacy worker")
					}
				case <-time.After(5 * time.Second):
					err = errors.New("startup helper did not run")
				}
			}
		}
	} else if call.Program == "systemctl" && strings.Join(call.Args, " ") == "--user --no-ask-password restart yakker-recording.service" && d.restartRecorder != nil {
		err = d.restartRecorder()
	} else if call.Program == "omarchy-shell" && len(call.Args) == 2 && call.Args[0] == "io.github.joega.yakker" {
		d.mu.Lock()
		controller := d.controller
		d.mu.Unlock()
		switch call.Args[1] {
		case "status":
			_, err = w.Write(mustJSON(controller.snapshot()))
		case "checkUpdate":
			var serial int64
			serial, err = controller.send(r.Context(), map[string]any{"action": "status"})
			if err == nil {
				_, err = fmt.Fprint(w, serial)
			}
		case "prepareUpdate", "cancelUpdate":
			_, err = controller.send(r.Context(), map[string]any{"action": call.Args[1]})
		default:
			err = errors.New("unexpected desktop IPC")
		}
	} else {
		err = errors.New("refusing nonfixture desktop command")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func acceptanceDesktopServer(t *testing.T, d *acceptanceDesktop, bin string) (string, string) {
	t.Helper()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(nonce[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Yakker-Acceptance") != token {
			http.Error(w, "wrong fixture token", http.StatusForbidden)
			return
		}
		d.bridge(w, r)
	}))
	t.Cleanup(server.Close)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"omarchy", "omarchy-shell", "systemctl"} {
		if err = os.Symlink(executable, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	return server.URL, token
}
