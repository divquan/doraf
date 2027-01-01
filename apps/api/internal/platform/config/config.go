// Package config reads and checks every setting the service uses.
package config

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Secret is text that must never be printed. Convert it to string to use it.
type Secret string

func (Secret) String() string   { return "[secret]" }
func (Secret) GoString() string { return "[secret]" }

// Key is key material that must never be printed.
type Key []byte

func (Key) String() string   { return "[key]" }
func (Key) GoString() string { return "[key]" }

type Config struct {
	Production  bool
	Port        int
	DatabaseURL Secret
	// MigrationURL is for schema changes, and may use another database role.
	MigrationURL Secret

	TLS      TLS
	Keys     Keys
	Paystack Paystack
	Hubtel   *Hubtel // nil when SMS is not configured
	Loops    *Loops  // nil when email is not configured
	Alerts   *Alerts // nil when problems only go to the logs
	Agents   Agents
	Internal Internal

	StorefrontURL string

	// WebAppSecret proves that a web app is calling, so that its word on who is
	// using it can be trusted for rate limits.
	WebAppSecret Secret
}

// TLS is off when Domains is empty, and something else must then handle HTTPS.
type TLS struct {
	Domains  []string
	Port     int
	CacheDir string
}

// Keys are separate for each purpose, and none may be reused (ADR-0012).
type Keys struct {
	VoucherMaster         Key
	VoucherFingerprint    Key
	SessionFingerprint    Key
	EnrollmentFingerprint Key
	AgentPhoneEncryption  Key
	AgentPhoneFingerprint Key
	OTPFingerprint        Key
	ContactEncryption     Key
	ContactFingerprint    Key
}

type Paystack struct {
	SecretKey        Secret
	BaseURL          string
	GuestEmailDomain string
}

type Hubtel struct {
	ClientID     string
	ClientSecret Secret
	SenderID     string
	URL          string
}

type Loops struct {
	APIKey          Secret
	TransactionalID string
	URL             string
}

// Alerts says where to send email about problems that need a person.
type Alerts struct {
	Email           string
	TransactionalID string // of a template in Loops
}

type Agents struct {
	OTPTTL          time.Duration
	OTPMaxAttempts  int
	RegistrationTTL time.Duration
	SessionTTL      time.Duration
}

// Internal covers administrators and support staff, who sign in with passkeys.
type Internal struct {
	RelyingPartyName string
	RelyingPartyID   string
	Origin           string
	ChallengeTTL     time.Duration
	SessionTTL       time.Duration
	EnrollmentTTL    time.Duration
}

// Lookup returns a setting, or "" when it is not set. os.Getenv is one.
type Lookup func(name string) string

// Load reports every problem at once, and never includes a secret's value.
func Load(lookup Lookup) (Config, error) {
	r := reader{lookup: lookup}
	production := r.production()
	database := r.databaseURL("DATABASE_URL")
	config := Config{
		Production:    production,
		Port:          r.port("PORT", 3000),
		DatabaseURL:   database,
		MigrationURL:  r.migrationURL(database),
		TLS:           r.tls(),
		Keys:          r.keys(),
		Paystack:      r.paystack(production),
		Hubtel:        r.hubtel(),
		Loops:         r.loops(),
		Alerts:        r.alerts(),
		StorefrontURL: r.storefrontURL(production),
		WebAppSecret:  r.webAppSecret(production),
		Agents: Agents{
			OTPTTL:          r.seconds("AGENT_AUTH_OTP_TTL_SECONDS", 300),
			OTPMaxAttempts:  r.positive("AGENT_AUTH_OTP_MAX_ATTEMPTS", 5),
			RegistrationTTL: r.seconds("AGENT_AUTH_REGISTRATION_TTL_SECONDS", 900),
			SessionTTL:      r.seconds("AGENT_AUTH_SESSION_TTL_SECONDS", 2_592_000),
		},
		Internal: r.internal(),
	}
	return config, errors.Join(r.problems...)
}

// LoadMigrationURL returns Config.MigrationURL for commands that need no other
// setting.
func LoadMigrationURL(lookup Lookup) (Secret, error) {
	r := reader{lookup: lookup}
	address := r.migrationURL("")
	if address == "" {
		address = r.databaseURL("DATABASE_URL")
	}
	return address, errors.Join(r.problems...)
}

// LoadPort returns the plain HTTP port, which the health check calls.
func LoadPort(lookup Lookup) (int, error) {
	r := reader{lookup: lookup}
	port := r.port("PORT", 3000)
	return port, errors.Join(r.problems...)
}

// LoadEnrollmentTTL returns how long an invitation to register a passkey lasts.
func LoadEnrollmentTTL(lookup Lookup) (time.Duration, error) {
	r := reader{lookup: lookup}
	validFor := r.enrollmentTTL()
	return validFor, errors.Join(r.problems...)
}

type reader struct {
	lookup   Lookup
	problems []error
}

func (r *reader) fail(format string, args ...any) {
	r.problems = append(r.problems, fmt.Errorf(format, args...))
}

// optional reads NAME, or the file that NAME_FILE points to.
func (r *reader) optional(name string) string {
	value := strings.TrimSpace(r.lookup(name))
	path := strings.TrimSpace(r.lookup(name + "_FILE"))
	if path == "" {
		return value
	}
	if value != "" {
		r.fail("set %s or %s_FILE, not both", name, name)
		return value
	}
	content, err := os.ReadFile(path)
	if err != nil {
		r.fail("%s_FILE: %w", name, err)
		return ""
	}
	return strings.TrimSpace(string(content))
}

func (r *reader) required(name string) string {
	value := r.optional(name)
	if value == "" {
		r.fail("%s is required", name)
	}
	return value
}

func (r *reader) or(name, fallback string) string {
	if value := r.optional(name); value != "" {
		return value
	}
	return fallback
}

func (r *reader) positive(name string, fallback int) int {
	value := r.optional(name)
	if value == "" {
		return fallback
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 {
		r.fail("%s must be a positive whole number", name)
	}
	return number
}

func (r *reader) seconds(name string, fallback int) time.Duration {
	return time.Duration(r.positive(name, fallback)) * time.Second
}

func (r *reader) port(name string, fallback int) int {
	port := r.positive(name, fallback)
	if port > 65_535 {
		r.fail("%s must be 65535 or less", name)
	}
	return port
}

func (r *reader) production() bool {
	switch r.or("APP_ENV", "development") {
	case "production":
		return true
	case "development":
	default:
		r.fail("APP_ENV must be development or production")
	}
	return false
}

func (r *reader) databaseURL(name string) Secret {
	value := r.required(name)
	if value != "" && !strings.HasPrefix(value, "postgresql://") &&
		!strings.HasPrefix(value, "postgres://") {
		r.fail("%s must be a PostgreSQL connection URL", name)
	}
	return Secret(value)
}

// migrationURL is DIRECT_URL, or the service's own address without it.
func (r *reader) migrationURL(service Secret) Secret {
	if r.optional("DIRECT_URL") == "" {
		return service
	}
	return r.databaseURL("DIRECT_URL")
}

func (r *reader) tls() TLS {
	var domains []string
	for domain := range strings.SplitSeq(r.optional("TLS_DOMAINS"), ",") {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" {
			continue
		}
		if !publicHostname(domain) {
			r.fail("TLS_DOMAINS must be public hostnames separated by commas")
			break
		}
		domains = append(domains, domain)
	}
	return TLS{
		Domains:  domains,
		Port:     r.port("TLS_PORT", 8443),
		CacheDir: r.or("TLS_CACHE_DIR", "/data/certificates"),
	}
}

func (r *reader) keys() Keys {
	const name = "DASHCHECKER_CRYPTO_KEYS_JSON"
	encoded := map[string]string{}
	if raw := r.required(name); raw == "" {
		return Keys{}
	} else if json.Unmarshal([]byte(raw), &encoded) != nil {
		// The parser's own message could quote key material.
		r.fail("%s must be a JSON object of strings", name)
		return Keys{}
	}

	owners := map[string]string{}
	key := func(field string, exact bool) Key {
		decoded, err := base64.StdEncoding.DecodeString(encoded[field])
		switch {
		case err != nil || len(decoded) < 32:
			r.fail("%s.%s must be at least 32 bytes in base64", name, field)
			return nil
		case exact && len(decoded) != 32:
			r.fail("%s.%s must be exactly 32 bytes in base64", name, field)
		}
		if owner, used := owners[string(decoded)]; used {
			r.fail("%s.%s and %s must be different keys", name, owner, field)
		}
		owners[string(decoded)] = field
		return decoded
	}
	return Keys{
		VoucherMaster:         key("VOUCHER_MASTER_KEY_BASE64", true),
		VoucherFingerprint:    key("VOUCHER_FINGERPRINT_KEY_BASE64", false),
		SessionFingerprint:    key("SESSION_FINGERPRINT_KEY_BASE64", false),
		EnrollmentFingerprint: key("INTERNAL_ENROLLMENT_FINGERPRINT_KEY_BASE64", false),
		AgentPhoneEncryption:  key("AGENT_PHONE_ENCRYPTION_KEY_BASE64", true),
		AgentPhoneFingerprint: key("AGENT_PHONE_FINGERPRINT_KEY_BASE64", false),
		OTPFingerprint:        key("OTP_FINGERPRINT_KEY_BASE64", false),
		ContactEncryption:     key("ORDER_CONTACT_ENCRYPTION_KEY_BASE64", true),
		ContactFingerprint:    key("ORDER_CONTACT_FINGERPRINT_KEY_BASE64", false),
	}
}

// paystack ties live money to production, and test money to everything else.
func (r *reader) paystack(production bool) Paystack {
	mode, prefix, fallbackMode, fallbackDomain := "sandbox", "sk_test_", "sandbox", "example.com"
	if production {
		mode, prefix, fallbackMode, fallbackDomain = "live", "sk_live_", "", ""
	}
	if r.or("PAYSTACK_MODE", fallbackMode) != mode {
		r.fail("PAYSTACK_MODE must be %s when APP_ENV is %s", mode,
			map[bool]string{true: "production", false: "development"}[production])
	}
	secret := r.required("PAYSTACK_SECRET_KEY")
	if secret != "" && !strings.HasPrefix(secret, prefix) {
		r.fail("PAYSTACK_SECRET_KEY must start with %s in %s mode", prefix, mode)
	}
	domain := strings.ToLower(r.or("PAYSTACK_GUEST_EMAIL_DOMAIN", fallbackDomain))
	if !publicHostname(domain) {
		r.fail("PAYSTACK_GUEST_EMAIL_DOMAIN must be a public email domain")
	}
	return Paystack{
		SecretKey:        Secret(secret),
		GuestEmailDomain: domain,
		BaseURL:          r.provider("PAYSTACK_BASE_URL", "https://api.paystack.co"),
	}
}

func (r *reader) hubtel() *Hubtel {
	hubtel := Hubtel{
		ClientID:     r.optional("HUBTEL_CLIENT_ID"),
		ClientSecret: Secret(r.optional("HUBTEL_CLIENT_SECRET")),
		SenderID:     r.optional("HUBTEL_SENDER_ID"),
		URL:          r.provider("HUBTEL_BASE_URL", "https://smsc.hubtel.com/v1/messages/send"),
	}
	switch {
	case hubtel.ClientID == "" && hubtel.ClientSecret == "" && hubtel.SenderID == "":
		return nil
	case hubtel.ClientID == "" || hubtel.ClientSecret == "" || hubtel.SenderID == "":
		r.fail("HUBTEL_CLIENT_ID, HUBTEL_CLIENT_SECRET, and HUBTEL_SENDER_ID must be set together")
	}
	return &hubtel
}

func (r *reader) loops() *Loops {
	loops := Loops{
		APIKey:          Secret(r.optional("LOOPS_API_KEY")),
		TransactionalID: r.optional("LOOPS_VOUCHER_TRANSACTIONAL_ID"),
		URL:             r.provider("LOOPS_BASE_URL", "https://app.loops.so/api/v1/transactional"),
	}
	switch {
	case loops.APIKey == "" && loops.TransactionalID == "":
		return nil
	case loops.APIKey == "" || loops.TransactionalID == "":
		r.fail("LOOPS_API_KEY and LOOPS_VOUCHER_TRANSACTIONAL_ID must be set together")
	}
	return &loops
}

func (r *reader) alerts() *Alerts {
	alerts := Alerts{Email: r.optional("ALERT_EMAIL"), TransactionalID: r.optional("LOOPS_ALERT_TRANSACTIONAL_ID")}
	switch {
	case alerts.Email == "" && alerts.TransactionalID == "":
		return nil
	case alerts.Email == "" || alerts.TransactionalID == "" || r.optional("LOOPS_API_KEY") == "":
		r.fail("ALERT_EMAIL, LOOPS_ALERT_TRANSACTIONAL_ID, and LOOPS_API_KEY must be set together")
	case !strings.Contains(alerts.Email, "@"):
		r.fail("ALERT_EMAIL must be an email address")
	}
	return &alerts
}

// provider allows plain HTTP only on this machine, for tests with fake servers.
func (r *reader) provider(name, fallback string) string {
	value := r.or(name, fallback)
	address, err := url.Parse(value)
	if err != nil || address.Host == "" ||
		(address.Scheme != "https" && !localHTTP(address)) {
		r.fail("%s must be an https:// URL", name)
	}
	return value
}

func (r *reader) storefrontURL(production bool) string {
	const name = "DASHCHECKER_STOREFRONT_URL"
	fallback := "http://localhost:3003"
	if production {
		fallback = ""
	}
	value := r.or(name, fallback)
	if !webOrigin(value) {
		r.fail("%s must be an https:// address without a path", name)
	}
	return value
}

func (r *reader) webAppSecret(production bool) Secret {
	const name = "DASHCHECKER_WEB_APP_SECRET"
	value := r.optional(name)
	switch {
	case value == "" && production:
		r.fail("%s is required", name)
	case value != "" && len(value) < 32:
		r.fail("%s must be at least 32 characters", name)
	}
	return Secret(value)
}

func (r *reader) internal() Internal {
	id := r.required("INTERNAL_AUTH_RP_ID")
	if id != "" && id != "localhost" && !hostname.MatchString(id) {
		r.fail("INTERNAL_AUTH_RP_ID must be a hostname without a scheme")
	}
	origin := r.required("INTERNAL_AUTH_ORIGIN")
	if origin != "" {
		if !webOrigin(origin) {
			r.fail("INTERNAL_AUTH_ORIGIN must be an https:// address without a path")
		} else if address, _ := url.Parse(origin); address.Hostname() != id &&
			!strings.HasSuffix(address.Hostname(), "."+id) {
			r.fail("INTERNAL_AUTH_ORIGIN must be on INTERNAL_AUTH_RP_ID or a subdomain of it")
		}
	}
	return Internal{
		RelyingPartyName: r.required("INTERNAL_AUTH_RP_NAME"),
		RelyingPartyID:   id,
		Origin:           origin,
		ChallengeTTL:     r.seconds("INTERNAL_AUTH_CHALLENGE_TTL_SECONDS", 300),
		SessionTTL:       r.seconds("INTERNAL_AUTH_SESSION_TTL_SECONDS", 28_800),
		EnrollmentTTL:    r.enrollmentTTL(),
	}
}

func (r *reader) enrollmentTTL() time.Duration {
	return r.seconds("INTERNAL_ENROLLMENT_TTL_SECONDS", 900)
}

var hostname = regexp.MustCompile(
	`^(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*$`)

func publicHostname(value string) bool {
	return len(value) <= 253 && strings.Contains(value, ".") &&
		hostname.MatchString(value) && !strings.HasSuffix(value, ".localhost")
}

// webOrigin accepts exactly scheme://host[:port], on HTTPS or this machine.
func webOrigin(value string) bool {
	address, err := url.Parse(value)
	return err == nil && address.Host != "" &&
		(address.Scheme == "https" || localHTTP(address)) &&
		value == address.Scheme+"://"+address.Host
}

func localHTTP(address *url.URL) bool {
	return address.Scheme == "http" &&
		(address.Hostname() == "localhost" || address.Hostname() == "127.0.0.1")
}
