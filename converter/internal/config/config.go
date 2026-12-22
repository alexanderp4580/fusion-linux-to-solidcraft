// Package config reads the process flags once and validates them.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"
)

type Config struct {
	Timeline       string
	OutDir         string
	CLI            string
	WorkDir        string
	CommandTimeout time.Duration
	StopAfter      int
	KeepGoing      bool
	LogLevel       slog.Level
	LogFormat      string
	Record         string
	FrozenDir      string
}

// Parse reads args (without the program name). Errors name the flag that is wrong.
func Parse(args []string, output io.Writer) (Config, error) {
	var c Config
	var level string
	fs := flag.NewFlagSet("fusion2sc", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&c.Timeline, "timeline", "", "path of the <design>.timeline.json file (required)")
	fs.StringVar(&c.OutDir, "out-dir", "", "folder for the script and the report (required)")
	fs.StringVar(&c.CLI, "cli", "", "absolute path of solidcraft-cli (required)")
	fs.StringVar(&c.WorkDir, "work-dir", "/tmp", "folder the SolidCraft session starts in")
	fs.DurationVar(&c.CommandTimeout, "command-timeout", 120*time.Second, "longest wait for one SolidCraft answer")
	fs.IntVar(&c.StopAfter, "stop-after", -1, "stop after this step index (debug); -1 runs every step")
	fs.BoolVar(&c.KeepGoing, "keep-going", false, "apply every step, also the ones that do not match Fusion (experiment)")
	fs.StringVar(&level, "log-level", "info", "debug, info, warn or error")
	fs.StringVar(&c.LogFormat, "log-format", "text", "text or json")
	fs.StringVar(&c.Record, "record", "", "write every request and reply of the session to this file")
	fs.StringVar(&c.FrozenDir, "frozen-dir", "", "folder with Fusion's own geometry for steps SolidCraft cannot build (optional)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if err := c.validate(level); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c *Config) validate(level string) error {
	for flagName, value := range map[string]string{"timeline": c.Timeline, "out-dir": c.OutDir, "cli": c.CLI} {
		if value == "" {
			return fmt.Errorf("flag -%s is required", flagName)
		}
	}
	if !filepath.IsAbs(c.CLI) {
		return fmt.Errorf("flag -cli must be an absolute path, got %q: a relative path breaks when the session changes folder", c.CLI)
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		return fmt.Errorf("flag -log-format must be text or json, got %q", c.LogFormat)
	}
	if c.CommandTimeout <= 0 {
		return errors.New("flag -command-timeout must be positive")
	}
	return c.LogLevel.UnmarshalText([]byte(level))
}
