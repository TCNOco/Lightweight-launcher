package plugin

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
)

type Args struct {
	Port          string
	PluginUUID    string
	RegisterEvent string
	Info          json.RawMessage
}

func ParseArgs(argv []string) (Args, error) {
	fs := flag.NewFlagSet("lightweight-launcher", flag.ContinueOnError)
	fs.SetOutput(discardWriter{})

	args := Args{}
	fs.StringVar(&args.Port, "port", "", "Stream Deck websocket port")
	fs.StringVar(&args.PluginUUID, "pluginUUID", "", "Stream Deck plugin UUID")
	fs.StringVar(&args.RegisterEvent, "registerEvent", "", "Stream Deck registration event")
	info := fs.String("info", "", "Stream Deck info JSON")

	if err := fs.Parse(argv); err != nil {
		return Args{}, err
	}
	if args.Port == "" {
		return Args{}, errors.New("missing -port")
	}
	if args.PluginUUID == "" {
		return Args{}, errors.New("missing -pluginUUID")
	}
	if args.RegisterEvent == "" {
		return Args{}, errors.New("missing -registerEvent")
	}
	if *info != "" {
		if !json.Valid([]byte(*info)) {
			return Args{}, fmt.Errorf("invalid -info JSON")
		}
		args.Info = json.RawMessage(*info)
	}
	return args, nil
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) {
	return len(p), nil
}
