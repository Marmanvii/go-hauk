package config

import "testing"

func TestLoadClampsAndDefaults(t *testing.T) {
	t.Setenv("HAUK_ALLOW_LINK_REQ", "")
	t.Setenv("HAUK_MAX_CACHED_PTS", "-5")
	t.Setenv("HAUK_MAX_SHOWN_PTS", "0")
	cfg := Load()
	if cfg.AllowLinkReq {
		t.Error("HAUK_ALLOW_LINK_REQ should default to false")
	}
	if cfg.MaxCachedPts != 1 {
		t.Errorf("MaxCachedPts = %d, want clamped to 1", cfg.MaxCachedPts)
	}
	if cfg.MaxShownPts != 1 {
		t.Errorf("MaxShownPts = %d, want clamped to 1", cfg.MaxShownPts)
	}
}

func TestLoadAllowsCustomLinksWhenEnabled(t *testing.T) {
	t.Setenv("HAUK_ALLOW_LINK_REQ", "true")
	if !Load().AllowLinkReq {
		t.Error("HAUK_ALLOW_LINK_REQ=true was ignored")
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	t.Setenv("HAUK_TRUSTED_PROXIES", "203.0.113.0/24, 198.51.100.7")
	if got := Load().TrustedProxies; got != "203.0.113.0/24, 198.51.100.7" {
		t.Errorf("TrustedProxies = %q", got)
	}
}
