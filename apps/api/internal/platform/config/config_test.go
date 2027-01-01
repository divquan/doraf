package config

import (
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var keyNames = []string{
	"VOUCHER_MASTER_KEY_BASE64", "VOUCHER_FINGERPRINT_KEY_BASE64",
	"SESSION_FINGERPRINT_KEY_BASE64", "INTERNAL_ENROLLMENT_FINGERPRINT_KEY_BASE64",
	"AGENT_PHONE_ENCRYPTION_KEY_BASE64", "AGENT_PHONE_FINGERPRINT_KEY_BASE64",
	"OTP_FINGERPRINT_KEY_BASE64", "ORDER_CONTACT_ENCRYPTION_KEY_BASE64",
	"ORDER_CONTACT_FINGERPRINT_KEY_BASE64",
}

func keysJSON(change map[string]string) string {
	keys := map[string]string{}
	for index, name := range keyNames {
		keys[name] = base64.StdEncoding.EncodeToString(
			[]byte(strings.Repeat(string(rune('a'+index)), 32)))
	}
	for name, value := range change {
		keys[name] = value
	}
	encoded, _ := json.Marshal(keys)
	return string(encoded)
}

func production() map[string]string {
	return map[string]string{
		"APP_ENV":                      "production",
		"DATABASE_URL":                 "postgresql://user:hunter2@db.example.com/app",
		"DASHCHECKER_CRYPTO_KEYS_JSON": keysJSON(nil),
		"DASHCHECKER_STOREFRONT_URL":   "https://shop.example.com",
		"PAYSTACK_MODE":                "live",
		"PAYSTACK_SECRET_KEY":          "sk_live_" + "hunter2",
		"PAYSTACK_GUEST_EMAIL_DOMAIN":  "guests.example.com",
		"INTERNAL_AUTH_RP_NAME":        "Dashchecker",
		"INTERNAL_AUTH_RP_ID":          "example.com",
		"INTERNAL_AUTH_ORIGIN":         "https://admin.example.com",
		"DASHCHECKER_WEB_APP_SECRET":   strings.Repeat("hunter2-", 4),
	}
}

func load(settings map[string]string) (Config, error) {
	return Load(func(name string) string { return settings[name] })
}

func TestLoadsProduction(t *testing.T) {
	config, err := load(production())
	if err != nil {
		t.Fatal(err)
	}
	if !config.Production || config.Port != 3000 || config.Hubtel != nil ||
		string(config.Keys.VoucherMaster) != strings.Repeat("a", 32) ||
		config.Agents.SessionTTL.Hours() != 720 {
		t.Errorf("unexpected config %+v", config)
	}
	for _, format := range []string{"%v", "%+v", "%#v"} {
		printed := fmt.Sprintf(format, config)
		if strings.Contains(printed, "hunter2") || strings.Contains(printed, "97, 97") ||
			strings.Contains(printed, "97 97") || strings.Contains(printed, "0x61, 0x61") {
			t.Errorf("%s prints a secret: %s", format, printed)
		}
	}
}

func TestRefusesBadSettings(t *testing.T) {
	cases := map[string]struct {
		change map[string]string
		want   string
	}{
		"mode":              {map[string]string{"APP_ENV": "staging"}, "APP_ENV must be"},
		"no database":       {map[string]string{"DATABASE_URL": ""}, "DATABASE_URL is required"},
		"other database":    {map[string]string{"DATABASE_URL": "mysql://x"}, "PostgreSQL connection URL"},
		"port":              {map[string]string{"PORT": "70000"}, "PORT must be 65535 or less"},
		"port text":         {map[string]string{"PORT": "http"}, "PORT must be a positive"},
		"zero lifetime":     {map[string]string{"AGENT_AUTH_OTP_TTL_SECONDS": "0"}, "positive whole number"},
		"sandbox money":     {map[string]string{"PAYSTACK_MODE": "sandbox"}, "PAYSTACK_MODE must be live"},
		"no mode":           {map[string]string{"PAYSTACK_MODE": ""}, "PAYSTACK_MODE must be live"},
		"test key":          {map[string]string{"PAYSTACK_SECRET_KEY": "sk_test_x"}, "must start with sk_live_"},
		"live in dev":       {map[string]string{"APP_ENV": "development"}, "PAYSTACK_MODE must be sandbox"},
		"guest domain":      {map[string]string{"PAYSTACK_GUEST_EMAIL_DOMAIN": "localhost"}, "public email domain"},
		"half Hubtel":       {map[string]string{"HUBTEL_CLIENT_ID": "x"}, "must be set together"},
		"half alerts":       {map[string]string{"ALERT_EMAIL": "owner@example.com"}, "must be set together"},
		"half Loops":        {map[string]string{"LOOPS_API_KEY": "x"}, "must be set together"},
		"insecure provider": {map[string]string{"PAYSTACK_BASE_URL": "http://api.example.com"}, "https:// URL"},
		"origin path":       {map[string]string{"INTERNAL_AUTH_ORIGIN": "https://admin.example.com/"}, "without a path"},
		"origin host":       {map[string]string{"INTERNAL_AUTH_ORIGIN": "https://notexample.com"}, "subdomain"},
		"storefront":        {map[string]string{"DASHCHECKER_STOREFRONT_URL": ""}, "DASHCHECKER_STOREFRONT_URL must be"},
		"no web app secret": {map[string]string{"DASHCHECKER_WEB_APP_SECRET": ""}, "DASHCHECKER_WEB_APP_SECRET is required"},
		"short web app secret": {map[string]string{"DASHCHECKER_WEB_APP_SECRET": "hunter2"},
			"at least 32 characters"},
		"TLS domain":    {map[string]string{"TLS_DOMAINS": "https://api.example.com"}, "TLS_DOMAINS must be"},
		"keys not JSON": {map[string]string{"DASHCHECKER_CRYPTO_KEYS_JSON": "hunter2"}, "must be a JSON object"},
		"missing key": {map[string]string{"DASHCHECKER_CRYPTO_KEYS_JSON": keysJSON(
			map[string]string{"OTP_FINGERPRINT_KEY_BASE64": ""})}, "OTP_FINGERPRINT_KEY_BASE64 must be at least"},
		"long master key": {map[string]string{"DASHCHECKER_CRYPTO_KEYS_JSON": keysJSON(
			map[string]string{"VOUCHER_MASTER_KEY_BASE64": base64.StdEncoding.EncodeToString(make([]byte, 33))})},
			"must be exactly 32"},
		"reused key": {map[string]string{"DASHCHECKER_CRYPTO_KEYS_JSON": keysJSON(
			map[string]string{"OTP_FINGERPRINT_KEY_BASE64": base64.StdEncoding.EncodeToString(
				[]byte(strings.Repeat("a", 32)))})}, "must be different keys"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			settings := production()
			for key, value := range test.change {
				settings[key] = value
			}
			_, err := load(settings)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %q", err, test.want)
			}
			if err != nil && strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the message prints a secret: %v", err)
			}
		})
	}
}

func TestReportsEveryProblem(t *testing.T) {
	_, err := load(nil)
	for _, name := range []string{"DATABASE_URL", "CRYPTO_KEYS", "PAYSTACK_SECRET_KEY", "INTERNAL_AUTH_RP_ID"} {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s is not reported in %v", name, err)
		}
	}
}

func TestReadsSecretsFromFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database-url")
	if err := os.WriteFile(path, []byte("postgresql://from-file/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := production()
	settings["DATABASE_URL_FILE"] = path
	if _, err := load(settings); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("a value and a file were both accepted: %v", err)
	}
	settings["DATABASE_URL"] = ""
	config, err := load(settings)
	if err != nil || string(config.DatabaseURL) != "postgresql://from-file/app" {
		t.Errorf("got %q, %v", string(config.DatabaseURL), err)
	}
	settings["DATABASE_URL_FILE"] = path + "-missing"
	if _, err := load(settings); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestMigrationsPreferTheDirectConnection(t *testing.T) {
	settings := production()
	lookup := func(name string) string { return settings[name] }
	if got, err := LoadMigrationURL(lookup); err != nil || string(got) != settings["DATABASE_URL"] {
		t.Errorf("got %q, %v", string(got), err)
	}
	if got, err := Load(lookup); err != nil || got.MigrationURL != got.DatabaseURL {
		t.Errorf("got %q, %v", string(got.MigrationURL), err)
	}
	settings["DIRECT_URL"] = "postgresql://migrator@db.example.com/app"
	if got, err := LoadMigrationURL(lookup); err != nil || string(got) != settings["DIRECT_URL"] {
		t.Errorf("got %q, %v", string(got), err)
	}
	if got, err := Load(lookup); err != nil || string(got.MigrationURL) != settings["DIRECT_URL"] ||
		string(got.DatabaseURL) != settings["DATABASE_URL"] {
		t.Errorf("got %q and %q, %v", string(got.DatabaseURL), string(got.MigrationURL), err)
	}
}
