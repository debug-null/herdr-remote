package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/relayenv"
	"github.com/0cv/herdr-mobile-relay/internal/tailscaleserve"
)

// The transports the phone can use to reach this computer. They are the
// same choices the relay scripts offer, expressed as one switch over the
// relay environment: the gateway list, the Tailscale port, and the
// Cloudflare tunnel mode.
const (
	transportStable    = "stable"
	transportTemporary = "temporary"
	transportCommunity = "community"
	transportTailscale = "tailscale"
	transportNone      = "none"

	// transportTailscaleOn is the name the console uses for the Tailscale
	// option; the stored setting is the port, not a flag.
	transportTailscaleOn = "tailscale-on"

	// transportTailscaleOff is a command rather than a state: it turns the
	// Tailscale transport off and leaves the relay on its usual route.
	transportTailscaleOff = "tailscale-off"
)

// communityGatewayDefault is the published community gateway list. The relay
// measures the candidates and registers with the healthiest one.
const communityGatewayDefault = "wss://gw1.herdr-mobile.dev,wss://gw2.herdr-mobile.dev"

// adminTransportOption describes one transport the user can switch to.
type adminTransportOption struct {
	Kind      string `json:"kind"`
	Active    bool   `json:"active"`
	Available bool   `json:"available"`
	Hint      string `json:"hint"`
}

// adminTransportState is the transport picture the console renders.
type adminTransportState struct {
	Current       string                 `json:"current"`
	Options       []adminTransportOption `json:"options"`
	BlockedReason string                 `json:"blocked_reason"`
}

// relayInstance describes the relay installation this process belongs to.
type relayInstance struct {
	backend           string
	name              string
	systemdLabel      string
	launchdLabel      string
	logDir            string
	cloudflaredConfig string
	defaultPort       int
	tailscalePort     int
}

func (s *Server) relayInstance() relayInstance {
	backend := s.cfg.Backend
	if backend == "" {
		backend = "herdr"
	}
	name := "herdr-mobile-relay"
	port := 8375
	tailscalePort := 8443
	if backend == "hc" {
		name = "herdr-mobile-relay-hc"
		port = 8377
		tailscalePort = 8444
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return relayInstance{
		backend:           backend,
		name:              name,
		systemdLabel:      name + ".service",
		launchdLabel:      "com." + name + ".service",
		logDir:            filepath.Join(home, "Library", "Logs", name),
		cloudflaredConfig: filepath.Join(home, ".cloudflared", "config-"+name+".yml"),
		defaultPort:       port,
		tailscalePort:     tailscalePort,
	}
}

// relayEnvPath is the relay environment file the background service reads.
func (s *Server) relayEnvPath() string {
	if path := relayenv.Path(); path != "" {
		return path
	}
	if s.cfg.RuntimeDir == "" {
		return ""
	}
	return filepath.Join(s.cfg.RuntimeDir, "relay.env")
}

// relayEnvKeys are the settings the console reads. They live in relay.env,
// which the service wrapper sources into its own environment, so the process
// environment is an equivalent source when the file cannot be located.
var relayEnvKeys = []string{
	"HERDR_GATEWAY_URL",
	"HERDR_GATEWAY_SELECTION",
	"HERDR_TAILSCALE_PORT",
	"HERDR_PUBLIC_URL",
	"HERDR_CLOUDFLARED_QUICK",
	"HERDR_RELAY_REARM_BOOTSTRAP",
	"CLOUDFLARED_CONFIG",
}

func (s *Server) relayEnvValues() (map[string]string, error) {
	values := map[string]string{}
	path := s.relayEnvPath()
	if path != "" {
		read, err := relayenv.Values(path)
		if err != nil {
			return nil, err
		}
		values = read
	}
	for _, key := range relayEnvKeys {
		if values[key] == "" {
			values[key] = os.Getenv(key)
		}
	}
	return values, nil
}

// transportState reads the relay environment and reports which transport is
// selected and which ones this machine can offer.
func (s *Server) transportState() adminTransportState {
	values, _ := s.relayEnvValues()
	instance := s.relayInstance()
	tailscalePort := values["HERDR_TAILSCALE_PORT"]
	gateway := values["HERDR_GATEWAY_URL"]
	quick := values["HERDR_CLOUDFLARED_QUICK"] == "1"
	cloudflaredConfig := values["CLOUDFLARED_CONFIG"]
	if cloudflaredConfig == "" {
		cloudflaredConfig = instance.cloudflaredConfig
	}

	current := transportNone
	switch {
	case tailscalePort != "":
		current = transportTailscale
	case strings.TrimSpace(gateway) != "":
		current = transportCommunity
	case quick:
		current = transportTemporary
	case fileReadable(cloudflaredConfig):
		current = transportStable
	}

	cloudflared := lookPath("cloudflared")
	stableAvailable := fileReadable(cloudflaredConfig)
	temporaryAvailable := cloudflared != ""
	communityAvailable := instance.backend != "hc"
	tailscaleAvailable := tailscaleBinary() != ""

	state := adminTransportState{
		Current: current,
		Options: []adminTransportOption{
			{
				Kind:      transportStable,
				Active:    current == transportStable,
				Available: stableAvailable,
				Hint:      "固定域名，手机每次用同一个地址。",
			},
			{
				Kind:      transportTemporary,
				Active:    current == transportTemporary,
				Available: temporaryAvailable,
				Hint:      "临时域名，不用买域名，但重启后地址会变。",
			},
			{
				Kind:      transportCommunity,
				Active:    current == transportCommunity,
				Available: communityAvailable,
				Hint:      "走社区网关，不需要 Cloudflare 账号。",
			},
			{
				Kind:      transportTailscaleOn,
				Active:    current == transportTailscale,
				Available: tailscaleAvailable,
				Hint:      "只在你自己的网络里，最私密。",
			},
		},
	}
	if !stableAvailable {
		state.Options[0].Hint = "还没有固定隧道的 cloudflared 配置，先装好固定隧道。"
	}
	if !temporaryAvailable {
		state.Options[1].Hint = "这台机器上没找到 cloudflared。"
	}
	if !communityAvailable {
		state.Options[2].Hint = "核心版（herdr-core）不支持社区网关。"
	}
	if !tailscaleAvailable {
		state.Options[3].Hint = "这台机器上没找到 Tailscale。"
	}
	if current == transportTailscale {
		state.Current = transportTailscaleOn
		state.BlockedReason = "Tailscale 常开时不能切换到其它方式，请先关闭 Tailscale。"
	}
	return state
}

// applyTransport rewrites the relay environment for the requested transport
// and restarts the background service so the change takes effect. The
// restart replaces this process, so callers must treat it as the last step.
func (s *Server) applyTransport(kind string) error {
	values, err := s.relayEnvValues()
	if err != nil {
		return err
	}
	path := s.relayEnvPath()
	if path == "" {
		return errors.New("找不到 relay 环境文件，无法切换远程方式。")
	}
	instance := s.relayInstance()

	switch kind {
	case transportStable:
		cloudflaredConfig := values["CLOUDFLARED_CONFIG"]
		if cloudflaredConfig == "" {
			cloudflaredConfig = instance.cloudflaredConfig
		}
		if !fileReadable(cloudflaredConfig) {
			return errors.New("还没有固定隧道的 cloudflared 配置，请先运行固定隧道安装向导。")
		}
		if err := relayenv.Unset(path, "HERDR_CLOUDFLARED_QUICK"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_RELAY_REARM_BOOTSTRAP"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_URL"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_SELECTION"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_TAILSCALE_PORT"); err != nil {
			return err
		}
	case transportTemporary:
		binary := lookPath("cloudflared")
		if binary == "" {
			return errors.New("这台机器上没有 cloudflared，临时隧道不可用。")
		}
		// A quick tunnel can be refused (Cloudflare rate-limits the account-less
		// API with 429). Committing the switch anyway would take the fixed
		// domain away and leave no address at all, so the tunnel is tried once
		// before anything is written.
		if err := quickTunnelProbe(binary, s.relayPort(values)); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_URL"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_SELECTION"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_TAILSCALE_PORT"); err != nil {
			return err
		}
		// The quick tunnel hostname changes on every launch, so a phone that
		// pairs against it cannot present the credential it stored under the
		// previous hostname. The enrolled devices are kept on purpose: a phone
		// that is paired with the fixed domain keeps working as soon as the
		// relay goes back to it, and the one-use invitation is armed again by
		// the pairing link endpoint, which replaces the invitation without
		// dropping the devices.
		if err := relayenv.Unset(path, "HERDR_RELAY_REARM_BOOTSTRAP"); err != nil {
			return err
		}
		if err := relayenv.Set(path, "HERDR_CLOUDFLARED_QUICK", "1"); err != nil {
			return err
		}
	case transportCommunity:
		if instance.backend == "hc" {
			return errors.New("核心版（herdr-core）不支持社区网关，请用固定隧道或 Tailscale。")
		}
		if err := relayenv.Unset(path, "HERDR_TAILSCALE_PORT"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_CLOUDFLARED_QUICK"); err != nil {
			return err
		}
		if err := relayenv.Set(path, "HERDR_GATEWAY_URL", communityGatewayDefault); err != nil {
			return err
		}
		if err := relayenv.Set(path, "HERDR_GATEWAY_SELECTION", "latency"); err != nil {
			return err
		}
	case transportTailscale, transportTailscaleOn:
		binary := tailscaleBinary()
		if binary == "" {
			return errors.New("这台机器上没有 Tailscale，无法开启。")
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_URL"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_GATEWAY_SELECTION"); err != nil {
			return err
		}
		if err := relayenv.Unset(path, "HERDR_CLOUDFLARED_QUICK"); err != nil {
			return err
		}
		if err := relayenv.Set(path, "HERDR_TAILSCALE_PORT", fmt.Sprintf("%d", s.tailscalePort(values))); err != nil {
			return err
		}
	case transportTailscaleOff:
		if err := relayenv.Unset(path, "HERDR_TAILSCALE_PORT"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("未知的远程方式：%s", kind)
	}
	return nil
}

// tailscalePort is the HTTPS port Tailscale Serve publishes the relay on.
func (s *Server) tailscalePort(values map[string]string) int {
	if raw := values["HERDR_TAILSCALE_PORT"]; raw != "" {
		if port, err := parsePort(raw); err == nil {
			return port
		}
	}
	if raw := os.Getenv("HERDR_TAILSCALE_PORT"); raw != "" {
		if port, err := parsePort(raw); err == nil {
			return port
		}
	}
	return s.relayInstance().tailscalePort
}

// publishTailscale maps the relay port through Tailscale Serve. It runs
// before the relay restarts so the phone keeps a route while the new relay
// comes up.
func (s *Server) publishTailscale(values map[string]string) error {
	port := s.tailscalePort(values)
	relayPort := s.relayPort(values)
	code, err := tailscaleserve.Run([]string{"serve", "--bg", "--port", fmt.Sprintf("%d", port), "--relay-port", fmt.Sprintf("%d", relayPort)}, io.Discard, io.Discard)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("Tailscale Serve 发布失败（退出码 %d）", code)
	}
	return nil
}

// unpublishTailscale removes the Tailscale Serve mapping.
func (s *Server) unpublishTailscale(values map[string]string) error {
	port := s.tailscalePort(values)
	relayPort := s.relayPort(values)
	code, err := tailscaleserve.Run([]string{"off", "--port", fmt.Sprintf("%d", port), "--relay-port", fmt.Sprintf("%d", relayPort)}, io.Discard, io.Discard)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("关闭 Tailscale Serve 失败（退出码 %d）", code)
	}
	return nil
}

func (s *Server) relayPort(values map[string]string) int {
	if raw := values["HERDR_RELAY_PORT"]; raw != "" {
		if port, err := parsePort(raw); err == nil {
			return port
		}
	}
	if s.cfg.Port > 0 {
		return s.cfg.Port
	}
	return s.relayInstance().defaultPort
}

// restartRelayService restarts the background service so the new relay
// environment takes effect. On Darwin the service is a launchd job.
func (s *Server) restartRelayService() error {
	instance := s.relayInstance()
	if runtime.GOOS == "darwin" {
		target := "gui/" + fmt.Sprintf("%d", os.Getuid()) + "/" + instance.launchdLabel
		if output, err := exec.Command("launchctl", "kickstart", "-k", target).CombinedOutput(); err != nil {
			return fmt.Errorf("重启中继服务失败：%s", strings.TrimSpace(string(output)))
		}
		return nil
	}
	if output, err := exec.Command("systemctl", "--user", "restart", instance.systemdLabel).CombinedOutput(); err != nil {
		return fmt.Errorf("重启中继服务失败：%s", strings.TrimSpace(string(output)))
	}
	return nil
}

// serviceState reports whether the background relay service is installed and
// whether it is running right now.
func (s *Server) serviceState() (bool, bool) {
	instance := s.relayInstance()
	home, err := os.UserHomeDir()
	if err != nil {
		return false, false
	}
	if runtime.GOOS == "darwin" {
		plist := filepath.Join(home, "Library", "LaunchAgents", instance.launchdLabel+".plist")
		installed := fileReadable(plist)
		running := false
		target := "gui/" + fmt.Sprintf("%d", os.Getuid()) + "/" + instance.launchdLabel
		if err := exec.Command("launchctl", "print", target).Run(); err == nil {
			running = true
		}
		return installed, running
	}
	unit := filepath.Join(home, ".config", "systemd", "user", instance.systemdLabel)
	installed := fileReadable(unit)
	running := false
	if err := exec.Command("systemctl", "--user", "is-active", "--quiet", instance.systemdLabel).Run(); err == nil {
		running = true
	}
	return installed, running
}

// serviceAction starts, stops or restarts the background relay service.
// Stopping it also stops this process, so the caller answers the request
// first and acts afterwards.
func (s *Server) serviceAction(action string) error {
	instance := s.relayInstance()
	installed, running := s.serviceState()
	switch action {
	case "restart":
		if !installed {
			return errors.New("中继服务还没安装。")
		}
		return s.restartRelayService()
	case "start":
		if !installed {
			return s.installRelayService()
		}
		if running {
			return s.restartRelayService()
		}
		if runtime.GOOS == "darwin" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			plist := filepath.Join(home, "Library", "LaunchAgents", instance.launchdLabel+".plist")
			target := "gui/" + fmt.Sprintf("%d", os.Getuid()) + "/" + instance.launchdLabel
			output, err := exec.Command("launchctl", "bootstrap", "gui/"+fmt.Sprintf("%d", os.Getuid()), plist).CombinedOutput()
			if err != nil && !strings.Contains(string(output), "service already loaded") {
				return fmt.Errorf("启动中继服务失败：%s", strings.TrimSpace(string(output)))
			}
			output, err = exec.Command("launchctl", "kickstart", "-k", target).CombinedOutput()
			if err != nil {
				return fmt.Errorf("启动中继服务失败：%s", strings.TrimSpace(string(output)))
			}
			return nil
		}
		if output, err := exec.Command("systemctl", "--user", "start", instance.systemdLabel).CombinedOutput(); err != nil {
			return fmt.Errorf("启动中继服务失败：%s", strings.TrimSpace(string(output)))
		}
		return nil
	case "stop":
		if !installed {
			return errors.New("中继服务还没安装。")
		}
		if runtime.GOOS == "darwin" {
			target := "gui/" + fmt.Sprintf("%d", os.Getuid()) + "/" + instance.launchdLabel
			if output, err := exec.Command("launchctl", "bootout", target).CombinedOutput(); err != nil {
				return fmt.Errorf("停止中继服务失败：%s", strings.TrimSpace(string(output)))
			}
			return nil
		}
		if output, err := exec.Command("systemctl", "--user", "stop", instance.systemdLabel).CombinedOutput(); err != nil {
			return fmt.Errorf("停止中继服务失败：%s", strings.TrimSpace(string(output)))
		}
		return nil
	default:
		return fmt.Errorf("未知的服务操作：%s", action)
	}
}

// installRelayService runs the shipped installer so the background service
// matches this release.
func (s *Server) installRelayService() error {
	script := filepath.Join(releaseRoot(), "relay", "install-service.sh")
	if !fileReadable(script) {
		return errors.New("找不到服务安装脚本，请先安装中继服务。")
	}
	command := exec.Command("bash", script)
	command.Env = append(os.Environ(), "HERDR_RELAY_ENV="+s.relayEnvPath())
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("安装中继服务失败：%s", strings.TrimSpace(string(output)))
	}
	return nil
}

// releaseRoot is the directory the running binary lives in. The relay
// scripts are shipped next to it.
func releaseRoot() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(executable)
}

func fileReadable(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// quickTunnelProbeTimeout bounds how long a probe waits for a hostname.
const quickTunnelProbeTimeout = 20 * time.Second

// quickTunnelProbe runs the real probe; tests replace it.
var quickTunnelProbe = probeQuickTunnel

// probeQuickTunnel asks Cloudflare for a throwaway quick tunnel and reports
// whether one came up. The tunnel is closed as soon as the answers is known;
// it exists only to prove the switch will not leave the machine unreachable.
func probeQuickTunnel(binary string, port int) error {
	if binary == "" {
		return errors.New("这台机器上没有 cloudflared，临时隧道不可用。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), quickTunnelProbeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "tunnel", "--config", "/dev/null", "--url", fmt.Sprintf("http://127.0.0.1:%d", port))
	// The quick tunnel talks to the Cloudflare API over HTTPS, and a corporate
	// proxy in the environment answers that request with something cloudflared
	// cannot parse. The tunnel data path is QUIC and never used the proxy.
	command.Env = withoutProxyEnv(os.Environ())
	stdout, err := command.StdoutPipe()
	if err != nil {
		return fmt.Errorf("临时隧道自检失败：%w", err)
	}
	command.Stderr = command.Stdout
	if err := command.Start(); err != nil {
		return fmt.Errorf("临时隧道自检失败：%w", err)
	}
	defer func() {
		if command.Process != nil {
			_ = command.Process.Kill()
		}
		_ = command.Wait()
	}()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	found := false
	rateLimited := false
	for scanner.Scan() {
		line := scanner.Text()
		if quickTunnelHostPattern.MatchString(line) {
			found = true
			break
		}
		if strings.Contains(line, "429") || strings.Contains(line, "Too Many Requests") {
			rateLimited = true
		}
	}
	if found {
		return nil
	}
	if rateLimited {
		return errors.New("Cloudflare 现在拒开了临时隧道（接口限流），请过几分钟再试，或者改用固定域名。")
	}
	return errors.New("Cloudflare 没能开出临时隧道，请过一会儿再试，或者改用固定域名。")
}

// quickTunnelHostPattern matches the hostname cloudflared prints once a quick
// tunnel is up.
var quickTunnelHostPattern = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// withoutProxyEnv drops the HTTP proxy settings cloudflared must not inherit.
func withoutProxyEnv(env []string) []string {
	drop := map[string]bool{
		"http_proxy": true, "https_proxy": true, "all_proxy": true,
		"HTTP_PROXY": true, "HTTPS_PROXY": true, "ALL_PROXY": true,
	}
	filtered := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if drop[key] {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func lookPath(binary string) string {
	path, err := exec.LookPath(binary)
	if err != nil {
		return ""
	}
	return path
}

// tailscaleBinary finds the Tailscale CLI, preferring the system bundle the
// relay scripts use on macOS.
func tailscaleBinary() string {
	if path := os.Getenv("HERDR_TAILSCALE_BIN"); path != "" {
		return path
	}
	if runtime.GOOS == "darwin" {
		bundle := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
		if fileReadable(bundle) {
			return bundle
		}
	}
	return lookPath("tailscale")
}

func parsePort(raw string) (int, error) {
	port := 0
	for _, character := range raw {
		if character < '0' || character > '9' {
			return 0, fmt.Errorf("not a port: %q", raw)
		}
		port = port*10 + int(character-'0')
		if port > 65535 {
			return 0, fmt.Errorf("port out of range: %q", raw)
		}
	}
	if port == 0 {
		return 0, fmt.Errorf("not a port: %q", raw)
	}
	return port, nil
}
