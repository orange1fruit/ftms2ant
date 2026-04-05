package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/orange1fruit/ftms2ant/internal/app"
	"github.com/orange1fruit/ftms2ant/internal/buildinfo"
	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/logx"
)

func main() {
	baseLogger := log.New(os.Stderr, "ftms2ant: ", log.LstdFlags|log.Lmicroseconds)
	if err := run(baseLogger, os.Stdout, os.Stderr, os.Args[1:]); err != nil {
		baseLogger.Printf("[ERROR] fatal: %v", err)
		os.Exit(1)
	}
}

func run(baseLogger *log.Logger, stdout, stderr io.Writer, args []string) error {
	if len(args) == 0 {
		return usageError("missing command")
	}

	switch args[0] {
	case "run":
		return runLive(baseLogger, stderr, args[1:])
	case "replay":
		return runReplay(baseLogger, stderr, args[1:])
	case "sample-config":
		_, err := io.WriteString(stdout, config.SampleYAML())
		return err
	case "version":
		_, err := fmt.Fprintln(stdout, buildinfo.Summary())
		return err
	case "help", "-h", "--help":
		_, err := io.WriteString(stdout, usageText())
		return err
	default:
		return usageError("unknown command: " + args[0])
	}
}

func runLive(baseLogger *log.Logger, stderr io.Writer, args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)

	configPath := fs.String("config", "/etc/ftms2ant/config.yaml", "path to config file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.LoadFile(*configPath)
	if err != nil {
		return err
	}

	logger, err := logx.New(baseLogger, cfg.Service.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Infof("starting live bridge ble_adapter=%s ant_mode=%s ant_serial=%s log_level=%s", cfg.BLE.Adapter, cfg.ANT.Mode, cfg.ANT.SerialPath, cfg.Service.LogLevel)
	return app.Run(ctx, cfg, logger)
}

func runReplay(baseLogger *log.Logger, stderr io.Writer, args []string) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(stderr)

	inputPath := fs.String("input", "", "path to FTMS log file")
	configPath := fs.String("config", "", "optional path to config file")
	realtime := fs.Bool("realtime", false, "respect packet timing from the input log")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inputPath == "" {
		return usageError("replay requires --input")
	}

	cfg := config.Default()
	var err error
	if *configPath != "" {
		cfg, err = config.LoadFile(*configPath)
		if err != nil {
			return err
		}
	}

	logger, err := logx.New(baseLogger, cfg.Service.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Infof("starting replay input=%s realtime=%t ant_mode=%s log_level=%s", *inputPath, *realtime, cfg.ANT.Mode, cfg.Service.LogLevel)
	return app.Replay(ctx, cfg, *inputPath, *realtime, logger)
}

func usageText() string {
	return "usage:\n" +
		"  ftms2ant run --config /etc/ftms2ant/config.yaml\n" +
		"  ftms2ant replay --input testdata/ftms-replay.log [--config /etc/ftms2ant/config.yaml] [--realtime]\n" +
		"  ftms2ant sample-config\n" +
		"  ftms2ant version\n" +
		"  ftms2ant help\n"
}

func usageError(message string) error {
	return errors.New(message + "\n" + usageText())
}
