package openrtc

import (
	"errors"
	"reflect"
	"testing"
)

func TestAvailableProviders(t *testing.T) {
	got := AvailableProviders()
	if len(got) != 10 {
		t.Fatalf("got %d providers, want 10", len(got))
	}

	for i := 1; i < len(got); i++ {
		if got[i-1].Name >= got[i].Name {
			t.Fatalf("providers are not sorted: %q before %q", got[i-1].Name, got[i].Name)
		}
	}
}

func TestAvailableTransports(t *testing.T) {
	got := AvailableTransports()
	names := make([]string, 0, len(got))
	for _, item := range got {
		names = append(names, item.Name)
	}

	want := []string{"datachannel", "seichannel", "videochannel", "vp8channel"}
	if len(buildTransportNames()) == 3 {
		want = []string{"datachannel", "seichannel", "vp8channel"}
	}

	if !reflect.DeepEqual(names, want) {
		t.Fatalf("transports = %v, want %v", names, want)
	}
}

func TestProviderEngines(t *testing.T) {
	want := map[string]string{
		"dion":       "dion",
		"jitsi":      "jitsi",
		"ktalk":      "jitsi",
		"max":        "max",
		"mtslink":    "mtslink",
		"salutejazz": "salutejazz",
		"telemost":   "goolom",
		"vkcalls":    "vkcalls",
		"wbstream":   "livekit",
	}

	for provider, engine := range want {
		info, err := GetProviderInfo(provider)
		if err != nil {
			t.Fatalf("GetProviderInfo(%q): %v", provider, err)
		}
		if info.Engine != engine {
			t.Fatalf("provider %q engine = %q, want %q", provider, info.Engine, engine)
		}
	}

	info, err := GetProviderInfo("none")
	if err != nil {
		t.Fatal(err)
	}
	if info.Engine != "" {
		t.Fatalf("provider none engine = %q, want empty", info.Engine)
	}
}

func TestGetProviderInfo(t *testing.T) {
	info, err := GetProviderInfo(" dion ")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "dion" {
		t.Fatalf("name = %q, want dion", info.Name)
	}

	for _, transport := range info.Transports {
		if transport.Name == "datachannel" && transport.Status != SupportUnsupported {
			t.Fatalf("DION/datachannel status = %q", transport.Status)
		}
		if transport.Name == "vp8channel" && transport.Status != SupportUnverified {
			t.Fatalf("DION/vp8channel status = %q", transport.Status)
		}
	}
}

func TestGetProviderInfoWarnings(t *testing.T) {
	info, err := GetProviderInfo("wbstream")
	if err != nil {
		t.Fatal(err)
	}

	for _, transport := range info.Transports {
		if transport.Name == "datachannel" {
			if transport.Status != SupportConditional {
				t.Fatalf("status = %q, want conditional", transport.Status)
			}
			if len(transport.Warnings) == 0 {
				t.Fatal("expected WB Stream warning")
			}
			return
		}
	}
	t.Fatal("datachannel not found")
}

func TestGetProviderInfoUnknown(t *testing.T) {
	_, err := GetProviderInfo("unknown")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("got %v, want ErrProviderNotFound", err)
	}
}

func TestCatalogReturnsIndependentSlices(t *testing.T) {
	transports := AvailableTransports()
	transports[0].Name = "changed"

	again := AvailableTransports()
	if again[0].Name == "changed" {
		t.Fatal("AvailableTransports returned shared slice")
	}

	info, err := GetProviderInfo("wbstream")
	if err != nil {
		t.Fatal(err)
	}
	info.Transports[0].Warnings = append(info.Transports[0].Warnings, "changed")

	againInfo, err := GetProviderInfo("wbstream")
	if err != nil {
		t.Fatal(err)
	}
	for _, transport := range againInfo.Transports {
		for _, warning := range transport.Warnings {
			if warning == "changed" {
				t.Fatal("GetProviderInfo returned shared warnings")
			}
		}
	}
}
