package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestRootForwardConfigurationLoad(t *testing.T) {
	old := Global
	t.Cleanup(func() { Global = old; viper.Reset() })
	for _, tc := range []struct {
		name, setting string
		want          bool
	}{
		{"omitted stays disabled", "", false},
		{"explicitly disabled", "root_forward_to_video: false\n", false},
		{"explicitly enabled", "root_forward_to_video: true\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			Global = &Config{}
			p := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(p, []byte("log_level: info\n"+tc.setting), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Load(p); err != nil {
				t.Fatal(err)
			}
			if Global.GetRootForwardToVideo() != tc.want {
				t.Fatalf("root forwarding=%v want %v", Global.GetRootForwardToVideo(), tc.want)
			}
		})
	}
}

func TestRootForwardEnvironmentWithoutYAMLSetting(t *testing.T) {
	old := Global
	t.Cleanup(func() { Global = old; viper.Reset() })
	viper.Reset()
	Global = &Config{}
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte("log_level: info\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FNTV_ROOT_FORWARD_TO_VIDEO", "true")
	if err := Load(p); err != nil {
		t.Fatal(err)
	}
	if !Global.GetRootForwardToVideo() {
		t.Fatal("root forwarding environment override was not loaded")
	}
}

func TestRootForwardRequiresProxyAndRestart(t *testing.T) {
	c := directConfig()
	c.Role = "media"
	c.DeliveryMode = "proxy"
	c.RootForwardToVideo = true
	if err := c.Validate(); err == nil {
		t.Fatal("media-only configuration accepted a proxy root-page option")
	}

	old := Global
	t.Cleanup(func() { Global = old; viper.Reset() })
	viper.Reset()
	Global = &Config{RootForwardToVideo: true, LogLevel: "info"}
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte("log_level: debug\nroot_forward_to_video: false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	handleConfigChange(p, nil)
	if !Global.GetRootForwardToVideo() || Global.GetLogLevel() != "debug" {
		t.Fatal("logging reload changed the startup-only root-page option")
	}
}
