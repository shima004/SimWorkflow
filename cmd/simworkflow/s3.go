package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"simworkflow/internal/config"
	"simworkflow/internal/storage"
)

func runS3(args []string, loadConfig func() (config.Config, error), out, errOut io.Writer) error {
	if len(args) == 0 || args[0] != "usage" {
		return errors.New("expected s3 usage")
	}
	flags := flag.NewFlagSet("s3 usage", flag.ContinueOnError)
	flags.SetOutput(errOut)
	prefix := flags.String("prefix", "", "only count objects whose keys start with this prefix")
	format := flags.String("format", "text", "output format: text or json")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("s3 usage accepts options only")
	}
	if *format != "text" && *format != "json" {
		return errors.New("format must be text or json")
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	usage, err := storage.New(c).Usage(ctx, *prefix)
	if err != nil {
		return fmt.Errorf("list S3 objects for usage: %w", err)
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(struct {
			Bucket string `json:"bucket"`
			Prefix string `json:"prefix"`
			storage.Usage
		}{Bucket: c.S3.Bucket, Prefix: *prefix, Usage: usage})
	}
	_, err = fmt.Fprintf(out, "Bucket: %s\nPrefix: %q\nObjects: %d\nSize: %s (%d bytes)\n",
		c.S3.Bucket, *prefix, usage.ObjectCount, downloadBytes(usage.SizeBytes), usage.SizeBytes)
	return err
}
