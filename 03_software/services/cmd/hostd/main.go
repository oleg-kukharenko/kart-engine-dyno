// SPDX-License-Identifier: Apache-2.0

// Command hostd is the host runtime (modular monolith).
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/api"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/control"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/mqtt"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/protocol"
	"github.com/oleg-kukharenko/kart-engine-dyno/services/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := runHealthcheck(); err != nil {
			log.Printf("hostd healthcheck: %v", err)
			os.Exit(1)
		}
		return
	}

	// `hostd hash-password [plain]` prints a bcrypt hash for use in
	// ROTAX_AUTH_USERS, so operators can move creds off plaintext. Reads the
	// password from the argument or stdin (stdin avoids leaking it into shell
	// history / the process table).
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		var plain string
		if len(os.Args) > 2 {
			plain = os.Args[2]
		} else {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				log.Fatalf("hostd hash-password: read stdin: %v", err)
			}
			plain = strings.TrimRight(string(data), "\r\n")
		}
		if plain == "" {
			log.Fatalf("hostd hash-password: empty password")
		}
		hash, err := api.HashPassword(plain)
		if err != nil {
			log.Fatalf("hostd hash-password: %v", err)
		}
		fmt.Println(hash)
		return
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	sil := newSILSource()
	runStore, closeStore := openRunStore()
	defer closeStore()
	var commandSink api.CommandSink = sil.setCommand
	var serial *serialSource
	if port := strings.TrimSpace(os.Getenv("ROTAX_SERIAL_PORT")); port != "" {
		file, err := openSerialPort(port)
		if err != nil {
			log.Fatalf("hostd: open serial %s: %v", port, err)
		}
		serial = newSerialSource(port, file)
		commandSink = serial.setCommand
	}

	// ROTAX_SIL=1 forces the built-in simulator even when a broker URL is set
	// (the Compose file always sets ROTAX_MQTT_URL), so the stack runs with no hardware.
	silForced := isTruthy(os.Getenv("ROTAX_SIL"))

	var mqttSrc *mqttSource
	if serial == nil && !silForced {
		if broker := strings.TrimSpace(os.Getenv("ROTAX_MQTT_URL")); broker != "" {
			standID := envOrDefault("MQTT_STAND_ID", "rotax-kz-ok")
			user := strings.TrimSpace(os.Getenv("ROTAX_MQTT_USER"))
			pass := os.Getenv("ROTAX_MQTT_PASS")
			ms, err := newMQTTSource(context.Background(), broker, standID, user, pass)
			if err != nil {
				log.Fatalf("hostd: mqtt connect %s: %v", broker, err)
			}
			mqttSrc = ms
			commandSink = ms.setCommand
		}
	}

	// Label the wired transport for /api/v1/status (truthful readiness, not a hardcode).
	transport := "sil"
	switch {
	case serial != nil:
		transport = "serial"
	case mqttSrc != nil:
		transport = "mqtt"
	case strings.EqualFold(os.Getenv("ROTAX_SIL"), "off"):
		transport = "bridge"
	}

	// Optional host-side safety supervisor (defense-in-depth). Disabled unless
	// hard limits are configured, in which case operator commands are routed
	// through it and it watches telemetry to trip a latched safe-off.
	opts := []api.Option{
		api.WithRunStore(runStore),
		api.WithAuthConfig(authConfigFromEnv()),
		api.WithTransport(transport),
	}
	if sup := newSupervisorFromEnv(commandSink); sup != nil {
		commandSink = sup.setCommand
		opts = append(opts, api.WithTelemetryObserver(sup.onTelemetry))
	}
	handler := api.NewServer(api.DashboardDir(), commandSink, opts...)

	switch {
	case serial != nil:
		go serial.run(handler)
		go serial.heartbeat()
		log.Printf("hostd: serial transport active; dashboard drives the stand, telemetry read from the device")
	case mqttSrc != nil:
		go mqttSrc.run(context.Background(), handler)
		log.Printf("hostd: MQTT transport active (broker %s); telemetry from stand/<id>/telemetry, commands to stand/<id>/cmd", strings.TrimSpace(os.Getenv("ROTAX_MQTT_URL")))
	case strings.EqualFold(os.Getenv("ROTAX_SIL"), "off"):
		log.Printf("hostd: SIL source disabled (ROTAX_SIL=off); telemetry expected via POST /telemetry (e.g. HIL bridge)")
	default:
		go sil.run(handler)
	}

	log.Printf("hostd: listening %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("hostd: %v", err)
	}
}

func runHealthcheck() error {
	addr := envOrDefault("HOSTD_HEALTH_ADDR", envOrDefault("HTTP_ADDR", ":8080"))
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	url := fmt.Sprintf("http://%s/api/v1/health", addr)
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// parseTrustedProxies turns a comma-separated list of CIDRs or bare IPs into
// networks. A bare IP becomes a /32 (v4) or /128 (v6). Invalid entries are
// logged and skipped.
func parseTrustedProxies(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			nets = append(nets, network)
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		log.Printf("hostd: ignoring invalid ROTAX_TRUSTED_PROXIES entry %q", entry)
	}
	return nets
}

func authConfigFromEnv() api.AuthConfig {
	rawUsers := strings.TrimSpace(os.Getenv("ROTAX_AUTH_USERS"))
	trustForward := strings.EqualFold(os.Getenv("ROTAX_TRUST_FORWARD_AUTH"), "true")
	authDisabled := strings.EqualFold(os.Getenv("ROTAX_AUTH_DISABLED"), "true")
	if rawUsers == "" && !trustForward {
		if authDisabled {
			log.Printf("hostd: WARNING auth explicitly disabled (ROTAX_AUTH_DISABLED=true); the API is unauthenticated")
			return api.AuthConfig{}
		}
		log.Fatalf("hostd: refusing to start without authentication — set ROTAX_AUTH_USERS (user:pass:role,...), or ROTAX_TRUST_FORWARD_AUTH=true behind a trusted proxy, or ROTAX_AUTH_DISABLED=true to opt out explicitly")
	}

	cfg := api.AuthConfig{
		Enabled:          true,
		Realm:            envOrDefault("ROTAX_AUTH_REALM", "ROTAX_KZ_OK"),
		TrustForwardAuth: trustForward,
		Users:            make(map[string]api.AuthUser),
	}
	if trustForward {
		// Only believe X-Forwarded-* identity from these client IPs. Default to
		// the loopback host addresses (the reverse proxy terminates on the same
		// host over loopback), so a direct hit on a non-loopback bind can't spoof
		// the auth headers. Note this is a "same host" boundary — a co-located
		// process on loopback can still forge headers; set ROTAX_FORWARD_AUTH_TOKEN
		// for a "the proxy specifically" boundary.
		rawProxies := strings.TrimSpace(os.Getenv("ROTAX_TRUSTED_PROXIES"))
		cfg.TrustedProxies = parseTrustedProxies(rawProxies)
		if len(cfg.TrustedProxies) == 0 {
			// Distinguish "unset" (safe loopback default) from "set but every entry
			// invalid" — the latter is an operator typo that would otherwise be
			// silently swallowed, trusting only loopback and locking out the real
			// off-host proxy. Fail hard so the misconfiguration is visible.
			if rawProxies != "" {
				log.Fatalf("hostd: ROTAX_TRUSTED_PROXIES=%q has no valid CIDR/IP entries; refusing to start (fix the allowlist or unset it to default to loopback)", rawProxies)
			}
			log.Printf("hostd: ROTAX_TRUST_FORWARD_AUTH=true with no ROTAX_TRUSTED_PROXIES — trusting loopback host only (127.0.0.1/32, ::1/128)")
			cfg.TrustedProxies = parseTrustedProxies("127.0.0.1/32,::1/128")
		}
		cfg.ForwardAuthToken = strings.TrimSpace(os.Getenv("ROTAX_FORWARD_AUTH_TOKEN"))
		if cfg.ForwardAuthToken == "" {
			log.Printf("hostd: no ROTAX_FORWARD_AUTH_TOKEN — forward-auth trusts any process on a trusted-proxy IP; set a shared secret to bind trust to the proxy")
		}
	}
	for _, entry := range strings.Split(rawUsers, ",") {
		entry = strings.TrimSpace(entry)
		// Split on the first and last colon so a password may itself contain
		// colons: everything between user: and :role is the password.
		first := strings.Index(entry, ":")
		last := strings.LastIndex(entry, ":")
		if first <= 0 || first == last {
			log.Printf("hostd: ignoring invalid ROTAX_AUTH_USERS entry %q (want user:pass:role)", entry)
			continue
		}
		username, password, roleRaw := entry[:first], entry[first+1:last], entry[last+1:]
		role, ok := api.ParseRole(roleRaw)
		if !ok {
			log.Printf("hostd: ignoring user %q with invalid role %q", username, roleRaw)
			continue
		}
		cfg.Users[username] = api.AuthUser{Password: password, Role: role}
	}
	if len(cfg.Users) == 0 && !cfg.TrustForwardAuth {
		if authDisabled {
			log.Printf("hostd: WARNING no valid users and auth explicitly disabled; the API is unauthenticated")
			return api.AuthConfig{}
		}
		log.Fatalf("hostd: ROTAX_AUTH_USERS has no valid users and auth is not explicitly disabled; refusing to start")
	}
	// Password hygiene: plaintext creds still authenticate (back-compat) but are
	// discouraged. Warn per user; under ROTAX_AUTH_REQUIRE_HASHED=true refuse to
	// start until every password is a bcrypt hash (use `hostd hash-password`).
	requireHashed := strings.EqualFold(os.Getenv("ROTAX_AUTH_REQUIRE_HASHED"), "true")
	var plaintext []string
	for name, u := range cfg.Users {
		if !api.IsBcryptHash(u.Password) {
			plaintext = append(plaintext, name)
		}
	}
	if len(plaintext) > 0 {
		sort.Strings(plaintext)
		if requireHashed {
			log.Fatalf("hostd: ROTAX_AUTH_REQUIRE_HASHED=true but these users have plaintext passwords: %s (run `hostd hash-password` and put the bcrypt hash in ROTAX_AUTH_USERS)", strings.Join(plaintext, ", "))
		}
		log.Printf("hostd: WARNING %d user(s) with plaintext passwords (%s); hash them with `hostd hash-password` and set ROTAX_AUTH_REQUIRE_HASHED=true", len(plaintext), strings.Join(plaintext, ", "))
	}
	log.Printf("hostd: auth enabled")
	return cfg
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func openRunStore() (store.RunStore, func()) {
	databaseURL := os.Getenv("DATABASE_URL")
	// The in-memory store is EPHEMERAL — runs and telemetry are lost on exit.
	// Falling back to it silently on a production stand means the service looks
	// healthy while persisting nothing, so it is only used when explicitly opted
	// into (dev / SIL / tests). Otherwise a missing or unreachable database is fatal.
	allowInMemory := strings.EqualFold(os.Getenv("ROTAX_ALLOW_INMEMORY"), "true")

	if databaseURL == "" {
		if allowInMemory {
			log.Printf("hostd: WARNING ROTAX_ALLOW_INMEMORY=true and DATABASE_URL empty — using the EPHEMERAL in-memory store; runs and telemetry are NOT persisted")
			return store.NewMemoryStore(), func() {}
		}
		log.Fatalf("hostd: DATABASE_URL is empty; refusing to start (set DATABASE_URL, or ROTAX_ALLOW_INMEMORY=true for an ephemeral in-memory store in dev/SIL)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	pgStore, err := store.NewPostgresStore(ctx, databaseURL)
	if err != nil {
		if allowInMemory {
			log.Printf("hostd: WARNING cannot connect DATABASE_URL (%v) and ROTAX_ALLOW_INMEMORY=true — using the EPHEMERAL in-memory store; data is NOT persisted", err)
			return store.NewMemoryStore(), func() {}
		}
		log.Fatalf("hostd: cannot connect DATABASE_URL: %v; refusing to start (fix the database, or set ROTAX_ALLOW_INMEMORY=true for an ephemeral store)", err)
	}

	log.Printf("hostd: using Postgres run store")
	return pgStore, func() { _ = pgStore.Close() }
}

type silSource struct {
	mu   sync.Mutex
	cmd  protocol.Command
	rpm  float64
	temp float64
}

func newSILSource() *silSource {
	return &silSource{rpm: 800, temp: 25}
}

func (s *silSource) setCommand(_ context.Context, cmd protocol.Command) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cmd = cmd
	return nil
}

func (s *silSource) run(server *api.Server) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	last := time.Now()
	for now := range ticker.C {
		dt := now.Sub(last).Seconds()
		last = now

		line := s.step(dt)
		if err := server.BroadcastTelemetryLine(line); err != nil {
			log.Printf("sil telemetry skipped: %v", err)
		}
	}
}

func (s *silSource) step(dt float64) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	throttlePermille := s.cmd.SP
	if s.cmd.Mode == protocol.ModeOff {
		throttlePermille = 0
	}
	throttle := float64(throttlePermille) / 1000
	brake := float64(s.cmd.Brake) / 1000
	targetRPM := 800.0
	if s.cmd.Run != protocol.RunStop {
		targetRPM += throttle * 5200
	}
	targetRPM -= brake * 1800
	if targetRPM < 0 {
		targetRPM = 0
	}

	response := math.Min(1, dt*2.8)
	s.rpm += (targetRPM - s.rpm) * response
	torque := 8 + throttle*34 - brake*10
	if torque < 0 {
		torque = 0
	}
	power := control.MechanicalPower(torque, s.rpm)

	heat := brake*22 + throttle*5
	cool := math.Max(0, s.temp-25) * 0.25
	s.temp += (heat - cool) * dt
	if s.temp < 25 {
		s.temp = 25
	}

	return protocol.EncodeTelemetry(protocol.Telemetry{
		RPM:         s.rpm,
		TorqueNm:    torque,
		PowerW:      power,
		TempC:       s.temp,
		ThrottleAct: throttlePermille,
		Mode:        s.cmd.Mode,
	})
}

// serialSource bridges hostd to a physically-wired DAQ over a serial port. It
// reads "D,..." telemetry lines and broadcasts them, and encodes dashboard
// setpoints as "C,..." command lines written to the device. A heartbeat re-sends
// the last command so the Pico watchdog does not fail-safe to off.
type serialSource struct {
	path string
	mu   sync.Mutex
	wmu  sync.Mutex // serializes writes so setpoint/heartbeat frames don't interleave
	port io.ReadWriteCloser
	last string
}

// writeLine sends one command frame, serialized against concurrent writers so
// a heartbeat resend can't interleave bytes with a fresh setpoint on the wire.
func (s *serialSource) writeLine(port io.ReadWriteCloser, line string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, err := io.WriteString(port, line)
	return err
}

func newSerialSource(path string, port io.ReadWriteCloser) *serialSource {
	return &serialSource{path: path, port: port}
}

func (s *serialSource) setCommand(_ context.Context, cmd protocol.Command) error {
	line, err := protocol.EncodeCommand(cmd)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.last = line
	port := s.port
	s.mu.Unlock()
	if port == nil {
		return nil
	}
	return s.writeLine(port, line)
}

func (s *serialSource) heartbeat() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		line := s.last
		port := s.port
		s.mu.Unlock()
		if line != "" && port != nil {
			_ = s.writeLine(port, line)
		}
	}
}

func (s *serialSource) run(server *api.Server) {
	backoff := 500 * time.Millisecond
	for {
		port := s.currentPort()
		if port == nil {
			s.reopen(&backoff)
			continue
		}
		reader := bufio.NewReader(port)
		for {
			line, err := reader.ReadString('\n')
			if err == nil {
				if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "D,") {
					_ = server.BroadcastTelemetryLine(trimmed)
				}
				continue
			}
			log.Printf("hostd: serial read on %s: %v; reconnecting", s.path, err)
			break
		}
		s.mu.Lock()
		if s.port != nil {
			_ = s.port.Close()
			s.port = nil
		}
		s.mu.Unlock()
		s.reopen(&backoff)
	}
}

func (s *serialSource) currentPort() io.ReadWriteCloser {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// reopen re-establishes the serial device with capped exponential backoff.
func (s *serialSource) reopen(backoff *time.Duration) {
	for {
		time.Sleep(*backoff)
		newPort, err := openSerialPort(s.path)
		if err == nil {
			s.mu.Lock()
			s.port = newPort
			s.mu.Unlock()
			log.Printf("hostd: serial reopened %s", s.path)
			*backoff = 500 * time.Millisecond
			return
		}
		log.Printf("hostd: serial reopen %s failed: %v", s.path, err)
		if *backoff < 5*time.Second {
			*backoff *= 2
		}
	}
}

type mqttSource struct {
	addr     string
	standID  string
	username string
	password string
	cmdTopic string
	telTopic string

	mu     sync.Mutex
	client *mqtt.Client
}

// newMQTTSource connects to the broker and subscribes to the stand telemetry
// topic. brokerURL accepts "tcp://host:port", "host:port", or "host" (port
// defaults to 1883). username/password are optional (empty = anonymous).
func newMQTTSource(ctx context.Context, brokerURL, standID, username, password string) (*mqttSource, error) {
	addr := strings.TrimPrefix(brokerURL, "tcp://")
	addr = strings.TrimPrefix(addr, "mqtt://")
	if !strings.Contains(addr, ":") {
		addr += ":1883"
	}
	m := &mqttSource{
		addr:     addr,
		standID:  standID,
		username: username,
		password: password,
		cmdTopic: fmt.Sprintf("stand/%s/cmd", standID),
		telTopic: fmt.Sprintf("stand/%s/telemetry", standID),
	}
	client, err := m.dial(ctx)
	if err != nil {
		return nil, err
	}
	m.client = client
	return m, nil
}

func (m *mqttSource) dial(ctx context.Context) (*mqtt.Client, error) {
	client, err := mqtt.Dial(ctx, m.addr, mqtt.Options{
		ClientID:  "hostd-" + m.standID,
		Keepalive: 30 * time.Second,
		Username:  m.username,
		Password:  m.password,
	})
	if err != nil {
		return nil, err
	}
	if err := client.Subscribe(m.telTopic, 0); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

// run drives the telemetry read loop and reconnects with capped backoff if the
// broker connection drops, so a broker restart doesn't permanently kill transport.
func (m *mqttSource) run(ctx context.Context, server *api.Server) {
	backoff := 500 * time.Millisecond
	for {
		m.mu.Lock()
		client := m.client
		m.mu.Unlock()

		if client == nil {
			c, err := m.dial(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Printf("hostd: mqtt reconnect to %s failed: %v", m.addr, err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}
				if backoff < 5*time.Second {
					backoff *= 2
				}
				continue
			}
			log.Printf("hostd: mqtt reconnected to %s", m.addr)
			backoff = 500 * time.Millisecond
			m.mu.Lock()
			m.client = c
			m.mu.Unlock()
			client = c
		}

		err := client.Run(ctx, func(_ string, payload []byte) {
			if line := strings.TrimSpace(string(payload)); strings.HasPrefix(line, "D,") {
				_ = server.BroadcastTelemetryLine(line)
			}
		})
		if ctx.Err() != nil {
			return
		}
		log.Printf("hostd: mqtt transport dropped: %v; reconnecting", err)
		m.mu.Lock()
		if m.client != nil {
			_ = m.client.Close()
			m.client = nil
		}
		m.mu.Unlock()
	}
}

func (m *mqttSource) setCommand(_ context.Context, cmd protocol.Command) error {
	line, err := protocol.EncodeCommand(cmd)
	if err != nil {
		return err
	}
	m.mu.Lock()
	client := m.client
	m.mu.Unlock()
	if client == nil {
		return fmt.Errorf("mqtt: not connected")
	}
	return client.Publish(m.cmdTopic, []byte(line))
}

// openSerialPort opens a Linux serial device in raw mode at 115200 8N1.
func openSerialPort(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	fd := int(file.Fd())
	termios, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	termios.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	termios.Oflag &^= unix.OPOST
	termios.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	termios.Cflag &^= unix.CSIZE | unix.PARENB | unix.CBAUD
	termios.Cflag |= unix.CS8 | unix.CREAD | unix.CLOCAL | unix.B115200
	termios.Ispeed = unix.B115200
	termios.Ospeed = unix.B115200
	termios.Cc[unix.VMIN] = 1
	termios.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, termios); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// isTruthy reports whether an env value means "on" (1, true, yes, on).
func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
