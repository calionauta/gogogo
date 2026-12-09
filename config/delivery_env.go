package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DeliveryConfig picks the transport for channels the app cannot deliver
// itself. The inbox is not one of them: in_app is written by the notifications
// feature, so a provider can never become a second owner of it.
//
// The transport is "off" by default. A clone never sends anything externally,
// and a deployment opts in explicitly — the same stance as GOAI_API_KEY and
// CREDITS_ENABLED.
type DeliveryConfig struct {
	// Transport is "off", "smtp" or "notify".
	Transport string
	// Notify is the engine's endpoint and credential. With the engine embedded
	// (the default) both are derived from it, so a deployment sets neither; an
	// external engine sets URL plus APIKey. Validate fails the boot when no
	// credential form is present.
	Notify struct {
		URL string
		// APIKey signs requests to an external engine, out of band.
		APIKey string
		// KeyFile is where the embedded engine writes its tenant key on boot.
		// Read on first send, because the program provisions it after the
		// features are mounted.
		KeyFile string
	}
}

// loadDeliveryEnv reads the delivery env. Split from Load for the file-size
// gate, matching loadAuthEnv.
func (cfg *Config) loadDeliveryEnv() {
	cfg.Delivery.Transport = strings.ToLower(getEnv("DELIVERY_TRANSPORT", "off"))
	cfg.Delivery.Notify.URL = getEnv("NOTIFY_URL", "")
	cfg.Delivery.Notify.APIKey = os.Getenv("NOTIFY_API_KEY")
	cfg.Delivery.Notify.KeyFile = getEnv("NOTIFY_API_KEY_FILE", "")
	// With the engine in this process there is no URL to write down: the
	// transport calls its mount directly (the root hands it over) and the only
	// thing missing is the tenant key, which the program writes on boot. An
	// explicit NOTIFY_URL still wins, and is how a deployment reaches a
	// different engine.
	if cfg.Delivery.Notify.URL == "" && cfg.Notify.Enabled &&
		cfg.Delivery.Notify.KeyFile == "" && cfg.Delivery.Notify.APIKey == "" {
		cfg.Delivery.Notify.KeyFile = filepath.Join(cfg.DataDir, "notify", "api.key")
	}
}

// Validate fails the boot on a delivery configuration that cannot work. It is
// called once from run(), before anything is built: a missing endpoint is a
// deploy error, not a runtime 500 discovered by a user.
func (cfg *Config) Validate() error {
	switch cfg.Delivery.Transport {
	case "", "off":
		return nil
	case "smtp":
		if cfg.Auth.SMTP.Addr == "" || cfg.Auth.SMTP.From == "" {
			return errors.New("config: DELIVERY_TRANSPORT=smtp needs SMTP_ADDR and SMTP_FROM")
		}
	case "notify":
		if cfg.Delivery.Notify.APIKey == "" && cfg.Delivery.Notify.KeyFile == "" {
			return errors.New("config: DELIVERY_TRANSPORT=notify needs NOTIFY_API_KEY or NOTIFY_API_KEY_FILE")
		}
		if cfg.Delivery.Notify.APIKey != "" && cfg.Delivery.Notify.URL == "" {
			return errors.New("config: DELIVERY_TRANSPORT=notify with NOTIFY_API_KEY needs NOTIFY_URL")
		}
	default:
		return fmt.Errorf("config: DELIVERY_TRANSPORT=%q is not off|smtp|notify", cfg.Delivery.Transport)
	}
	return nil
}
