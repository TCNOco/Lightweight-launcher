package plugin

import "testing"

func TestParseArgs(t *testing.T) {
	args, err := ParseArgs([]string{
		"-port", "1234",
		"-pluginUUID", "plugin",
		"-registerEvent", "registerPlugin",
		"-info", `{"application":{"version":"6.0"}}`,
	})
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if args.Port != "1234" || args.PluginUUID != "plugin" || args.RegisterEvent != "registerPlugin" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestParseArgsRequiresStreamDeckFields(t *testing.T) {
	if _, err := ParseArgs([]string{"-port", "1234"}); err == nil {
		t.Fatal("expected missing argument error")
	}
}
