package seed

import "testing"

func TestConfigBoolEntryGitForms(t *testing.T) {
	cases := []struct {
		name    string
		entry   cfgEntry
		want    bool
		wantErr bool
	}{
		{"hex one", cfgEntry{raw: "0x1", present: true}, true, false},
		{"hex zero", cfgEntry{raw: "0x0", present: true}, false, false},
		{"hex upper", cfgEntry{raw: "0X1", present: true}, true, false},
		{"hex sixteen", cfgEntry{raw: "0x10", present: true}, true, false},
		{"octal", cfgEntry{raw: "010", present: true}, true, false},
		{"octal zero", cfgEntry{raw: "00", present: true}, false, false},
		{"bad octal", cfgEntry{raw: "08", present: true}, false, true},
		{"binary rejected", cfgEntry{raw: "0b1", present: true}, false, true},
		{"underscore rejected", cfgEntry{raw: "1_0", present: true}, false, true},
		{"plus", cfgEntry{raw: "+1", present: true}, true, false},
		{"minus", cfgEntry{raw: "-1", present: true}, true, false},
		{"two", cfgEntry{raw: "2", present: true}, true, false},
		{"decimal one", cfgEntry{raw: "1", present: true}, true, false},
		{"decimal zero", cfgEntry{raw: "0", present: true}, false, false},
		{"hex padded", cfgEntry{raw: " 0x1 ", present: true}, true, false},
		{"true", cfgEntry{raw: "true", present: true}, true, false},
		{"yes upper", cfgEntry{raw: "YES", present: true}, true, false},
		{"on", cfgEntry{raw: "on", present: true}, true, false},
		{"false", cfgEntry{raw: "false", present: true}, false, false},
		{"no", cfgEntry{raw: "no", present: true}, false, false},
		{"off", cfgEntry{raw: "off", present: true}, false, false},
		{"empty value", cfgEntry{raw: "", present: true}, false, false},
		{"valueless", cfgEntry{valueless: true, present: true}, true, false},
		{"absent", cfgEntry{}, false, false},
		{"word", cfgEntry{raw: "maybe", present: true}, false, true},
		{"bare hex prefix", cfgEntry{raw: "0x", present: true}, false, true},
	}
	for _, tc := range cases {
		got, err := configBoolEntry(tc.entry, "coworktree.strict")
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: err = nil, want error (got %v)", tc.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: err = %v, want nil", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestConversionRewritesValuelessAutocrlf(t *testing.T) {
	cfg := map[string]cfgEntry{
		"core.autocrlf": {valueless: true, present: true},
	}
	if !conversionRewrites(cfg, nil) {
		t.Fatal("valueless core.autocrlf must rewrite like git boolean true")
	}
	if conversionRewrites(map[string]cfgEntry{}, nil) {
		t.Fatal("absent core.autocrlf must not rewrite")
	}
}
