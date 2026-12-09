package config

import (
	"os"
	"path/filepath"
)

// NotifyConfig is the embedded notify delivery engine: workflows of
// email/push/chat/sms/delay/digest steps, subscribers and their preferences,
// its own console.
//
// It is always compiled and on by default, exactly like the DagNats engine it
// runs on — notify is a dagnats *program*: it registers with the engine, which
// grants it storage and its own credentials, so there is no second process, no
// second engine and no extra port. NOTIFY_ENABLED=false no-ops it at runtime;
// with DAGNATS_ENABLED=false there is nothing to attach to, so it stays off.
//
// It is NOT a second owner of the inbox: in_app belongs to the notifications
// feature. Delivery through a provider is the delivery seam's job
// (DELIVERY_TRANSPORT), so notifying a user and recording that fact in the app
// stay separate concerns.
type NotifyConfig struct {
	Enabled bool
	// DBPath is notify's own SQLite file. Separate from app.db on purpose:
	// the two projects have different schema_migrations shapes and both own a
	// `notifications` table, and app.db may be remote Turso while notify runs
	// on plain SQLite.
	DBPath string
	// MasterKeyHex is the operator-pinned 32-byte AES-256-GCM key (64 hex
	// chars) notify seals credentials, API keys and secret step fields with.
	// It wins over MasterKeyPath, so a deployment can keep the key outside
	// the data volume.
	MasterKeyHex string
	// MasterKeyPath is where that key is generated and kept (mode 0600) when
	// NOTIFY_MASTER_KEY_HEX is unset. Generated rather than required because
	// the engine is on by default: a required secret would fail the boot of
	// every existing deployment on upgrade.
	MasterKeyPath string
	// APIKeyPath is where the program leaves the app's own tenant key (mode
	// 0600). The app is the only client that needs it: it signs its calls with
	// it, and the console broker exchanges it for an operator session, so no
	// human ever pastes a key into the console.
	APIKeyPath string
	// SeedPath is notify's NKey seed. The program creates it on first start
	// (mode 0600) and the engine identifies it by that key on every later
	// boot, so a restart re-attaches instead of registering again.
	SeedPath string
	// ConsoleURL is what notify's console links to for the engine console.
	ConsoleURL string
}

// loadNotifyEnv reads the notify env. Split from Load for the file-size gate,
// matching loadDeliveryEnv.
func (cfg *Config) loadNotifyEnv() {
	dir := filepath.Join(cfg.DataDir, "notify")
	cfg.Notify.Enabled = envBool("NOTIFY_ENABLED", defaultNotifyEnabled())
	cfg.Notify.DBPath = getEnv("NOTIFY_DB", filepath.Join(dir, "notify.db"))
	cfg.Notify.MasterKeyHex = os.Getenv("NOTIFY_MASTER_KEY_HEX")
	cfg.Notify.MasterKeyPath = getEnv("NOTIFY_MASTER_KEY_FILE", filepath.Join(dir, "master.key"))
	cfg.Notify.APIKeyPath = getEnv("NOTIFY_API_KEY_FILE", filepath.Join(dir, "api.key"))
	cfg.Notify.SeedPath = getEnv("NOTIFY_SEED", filepath.Join(dir, "notify.seed"))
	cfg.Notify.ConsoleURL = getEnv("NOTIFY_CONSOLE_URL", "/console/")
}

// defaultNotifyEnabled is true: notify ships in the unified build beside the
// engine it runs on, so a clone gets the console for free and an `--shape`
// or recipe trim is what removes it.
func defaultNotifyEnabled() bool { return true }
