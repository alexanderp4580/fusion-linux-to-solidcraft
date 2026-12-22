// Command fusion2sc converts one Fusion timeline into a SolidCraft script and proves every step against Fusion's record.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"fusionexport/converter/internal/config"
	"fusionexport/converter/internal/frozen"
	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/runner"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/scmcp"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

const (
	exitOK         = 0
	exitStepFail   = 1
	exitError      = 2
	exitDeferred   = 3
	exitFrozen     = 4
	exitDiffers    = 5
	exitIncomplete = 6
)

func main() { os.Exit(run()) }

func run() int {
	cfg, err := config.Parse(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fusion2sc:", err)
		return exitError
	}
	log := newLogger(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	code, err := convert(ctx, cfg, log)
	if err != nil {
		log.Error("fusion2sc.failed", "error", err)
	}
	return code
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

func convert(ctx context.Context, cfg config.Config, log *slog.Logger) (int, error) {
	design, err := timeline.Load(cfg.Timeline)
	if err != nil {
		return exitError, err
	}
	sessionCfg := scmcp.Config{CLI: cfg.CLI, WorkDir: cfg.WorkDir, CommandTimeout: cfg.CommandTimeout, AllowAnyPath: true, Logger: log}
	if cfg.Record != "" {
		tap, err := os.Create(cfg.Record)
		if err != nil {
			return exitError, fmt.Errorf("create record file: %w", err)
		}
		defer tap.Close()
		sessionCfg.Tap = tap
	}
	session, err := scmcp.Start(ctx, sessionCfg)
	if err != nil {
		return exitError, err
	}
	defer session.Close()
	opts := runner.Options{StopAfter: cfg.StopAfter, Tolerance: gate.Policy(), KeepGoing: cfg.KeepGoing}
	if cfg.FrozenDir != "" {
		source, err := frozen.Load(cfg.FrozenDir, safeName(design.Name))
		if err != nil {
			return exitError, err
		}
		opts.Frozen = source
	}
	r := runner.New(session, translate.NewRegistry(), log, opts)
	rep, script, runErr := r.Run(ctx, design)
	if err := resolveSketchIDs(script, replaySketchIDs(ctx, cfg.CLI)); err != nil {
		log.Error("sketch.ids", "error", err)
	}
	if err := writeScript(cfg, design.Name, script); err != nil {
		return exitError, err
	}
	if err := writeOutputs(ctx, cfg, design, rep, script, runErr == nil); err != nil {
		return exitError, err
	}
	if runErr != nil {
		if errors.Is(runErr, runner.ErrStepFailed) || errors.Is(runErr, translate.ErrUnsupported) {
			return exitStepFail, runErr
		}
		return exitError, runErr
	}
	if rep.Result == report.Incomplete {
		return exitIncomplete, errors.New("the shapes match but some sketch constraints, dimensions or links are missing: see the report")
	}
	if rep.Result == report.DiffersResult {
		return exitDiffers, errors.New("every body matches Fusion's record within the functional limits: see the report section Differences from Fusion")
	}
	if rep.Result == report.FrozenResult {
		return exitFrozen, errors.New("every body matches Fusion, but some steps use Fusion's own frozen geometry: see the report")
	}
	if rep.Result == report.GeometryExact {
		return exitDeferred, errors.New("every body matches Fusion, but some steps are deferred: see the report")
	}
	return exitOK, nil
}

func writeOutputs(ctx context.Context, cfg config.Config, design timeline.Design, rep report.Report, script []sc.Command, complete bool) error {
	base := filepath.Join(cfg.OutDir, safeName(design.Name))
	rep.Meta = metaOf(cfg, design, script, base)
	partial := !complete && rep.BuiltSteps() > 0
	rep.Meta.Partial = partial
	if complete || partial {
		if err := saveDesign(ctx, cfg, base); err != nil {
			return err
		}
		rep.Meta.ScFile = base + ".sc"
		rep.Meta.ScSHA256 = fileSHA256(base + ".sc")
	}
	if err := report.WriteJSON(base+".report.json", rep); err != nil {
		return err
	}
	return report.WriteMarkdown(base+".report.md", rep)
}

func writeScript(cfg config.Config, name string, script []sc.Command) error {
	raw, err := json.MarshalIndent(map[string]any{"commands": script}, "", " ")
	if err != nil {
		return fmt.Errorf("encode script: %w", err)
	}
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return fmt.Errorf("create output folder: %w", err)
	}
	return os.WriteFile(filepath.Join(cfg.OutDir, safeName(name)+".sc-script.json"), raw, 0o644)
}

// saveDesign replays the kept script in a fresh SolidCraft run and saves the design next to the report.
func saveDesign(ctx context.Context, cfg config.Config, base string) error {
	cmd := exec.CommandContext(ctx, cfg.CLI, "run", base+".sc-script.json", "--save", base+".sc", "--quiet")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("save %s.sc: %w: %s", base, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func metaOf(cfg config.Config, design timeline.Design, script []sc.Command, base string) report.Meta {
	strict, functional := gate.Policy(), report.Limits{}
	loose, face := gate.Functional()
	strictFace := gate.StrictFaces()
	functional = limitsOf(loose, face.Abs, face.Rel)
	meta := report.Meta{
		Generated: time.Now().Format(time.RFC3339), Timeline: cfg.Timeline, TimelineSHA256: fileSHA256(cfg.Timeline), CLI: cfg.CLI,
		FrozenDir: cfg.FrozenDir, StopAfter: cfg.StopAfter, ScriptFile: base + ".sc-script.json", ScriptCommands: len(script),
		Strict: limitsOf(strict, strictFace.Abs, strictFace.Rel), Functional: functional,
	}
	for _, p := range design.Parameters {
		meta.Parameters = append(meta.Parameters, report.Parameter{Name: p.Name, Expression: p.Expression})
	}
	return meta
}

func limitsOf(t gate.Tolerances, faceAbs, faceRel float64) report.Limits {
	return report.Limits{VolumeAbs: t.VolumeAbs, VolumeRel: t.VolumeRel, AreaAbs: t.AreaAbs, AreaRel: t.AreaRel,
		CenterMM: t.Center, BoxMM: t.Box, FaceAreaAbs: faceAbs, FaceAreaRel: faceRel}
}

func fileSHA256(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func safeName(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
}
