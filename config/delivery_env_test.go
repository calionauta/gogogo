package config

import "testing"

// TestValidateDelivery pins the fail-fast contract: an impossible transport
// combination is refused at boot, naming the missing variable, instead of
// turning into a 500 the first time a user schedules an e-mail.
func TestValidateDelivery(t *testing.T) {
	cases := []struct {
		name      string
		transport string
		url       string
		key       string
		keyFile   string
		smtp      bool
		wantErr   bool
	}{
		{name: "default off", transport: "", wantErr: false},
		{name: "explicit off", transport: "off", wantErr: false},
		{name: "notify complete", transport: "notify", url: "http://notify:3000", key: "k", wantErr: false},
		{name: "notify with key file", transport: "notify", keyFile: "/tmp/api.key"},
		{name: "notify without url", transport: "notify", key: "k", wantErr: true},
		{name: "notify without key", transport: "notify", url: "http://notify:3000", wantErr: true},
		{name: "external key without url", transport: "notify", key: "k", wantErr: true},
		{name: "smtp complete", transport: "smtp", smtp: true, wantErr: false},
		{name: "smtp without config", transport: "smtp", wantErr: true},
		{name: "unknown transport", transport: "carrier-pigeon", wantErr: true},
	}
	for _, tc := range cases {
		cfg := &Config{}
		cfg.Delivery.Transport = tc.transport
		cfg.Delivery.Notify.URL = tc.url
		cfg.Delivery.Notify.APIKey = tc.key
		cfg.Delivery.Notify.KeyFile = tc.keyFile
		if tc.smtp {
			cfg.Auth.SMTP.Addr = "smtp.example.com:587"
			cfg.Auth.SMTP.From = "noreply@example.com"
		}
		err := cfg.Validate()
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: Validate() error = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
}

// TestNotifyTransportDerivesTheEmbeddedTarget pins the auto-wiring: with the
// engine embedded and no NOTIFY_* in the environment, the transport points at
// the engine's own mount and reads the key file its boot writes, so enabling
// delivery is one variable rather than three.
func TestNotifyTransportDerivesTheEmbeddedTarget(t *testing.T) {
	t.Setenv("DELIVERY_TRANSPORT", "notify")
	t.Setenv("NOTIFY_ENABLED", "true")
	cfg := &Config{DataDir: t.TempDir()}
	cfg.Notify.Enabled = true
	cfg.Notify.APIKeyPath = cfg.DataDir + "/notify/api.key" // what loadNotifyEnv derives
	cfg.loadDeliveryEnv()

	if cfg.Delivery.Notify.URL != "" {
		t.Errorf("URL = %q, want empty: the transport calls the mount directly", cfg.Delivery.Notify.URL)
	}
	if want := cfg.DataDir + "/notify/api.key"; cfg.Delivery.Notify.KeyFile != want {
		t.Errorf("KeyFile = %q, want %q", cfg.Delivery.Notify.KeyFile, want)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate on the derived target: %v", err)
	}
}

// TestNotifyTransportKeepsAnExplicitURL pins the other half: an explicit
// NOTIFY_URL wins, which is how a deployment reaches a different engine.
func TestNotifyTransportKeepsAnExplicitURL(t *testing.T) {
	t.Setenv("DELIVERY_TRANSPORT", "notify")
	t.Setenv("NOTIFY_URL", "https://notify.example.com")
	t.Setenv("NOTIFY_API_KEY", "out-of-band")
	cfg := &Config{DataDir: t.TempDir()}
	cfg.loadDeliveryEnv()

	if cfg.Delivery.Notify.URL != "https://notify.example.com" {
		t.Errorf("URL = %q, want the explicit one", cfg.Delivery.Notify.URL)
	}
	if cfg.Delivery.Notify.KeyFile != "" {
		t.Errorf("KeyFile = %q, want empty when a key is given", cfg.Delivery.Notify.KeyFile)
	}
}
