package unified

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRootForwardServiceConfiguration(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		cfg := fixture(t, "proxy")
		s := cfg.Services["one"]
		s.RootForwardToVideo = enabled
		cfg.Services["one"] = s
		data, err := yaml.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := loaded.legacy("one", loaded.Services["one"]).GetRootForwardToVideo(); got != enabled {
			t.Fatalf("root forwarding=%v want %v", got, enabled)
		}
	}

	// Existing deployments omit the option and keep their original root route.
	cfg := fixture(t, "proxy")
	if cfg.legacy("one", cfg.Services["one"]).GetRootForwardToVideo() {
		t.Fatal("root forwarding was enabled by default")
	}
}

func TestRootForwardRejectsNonFNTVProxyService(t *testing.T) {
	for _, kind := range []string{"emby", "jellyfin"} {
		cfg := fixture(t, "proxy")
		s := cfg.Services["one"]
		s.Type = kind
		s.RootForwardToVideo = true
		cfg.Services["one"] = s
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted root forwarding for %s", kind)
		}
		if cfg.legacy("one", s).GetRootForwardToVideo() {
			t.Fatalf("root forwarding leaked into the %s adapter", kind)
		}
	}
	cfg := fixture(t, "media")
	s := cfg.Services["one"]
	s.RootForwardToVideo = true
	cfg.Services["one"] = s
	if err := cfg.Validate(); err == nil {
		t.Fatal("accepted root forwarding on a media-only service")
	}
}
