package main

import (
	"context"
	"flag"
	"fmt"
	mrand "math/rand"
	"os"
	"strings"
	"time"

	"spack/internal/config"
	"spack/internal/proto"
	"spack/internal/receiver"
	"spack/internal/sender"
	"spack/internal/util"
)

//
// =======================================================
// main: выбираем режим send/recv + парсим соответствующий конфиг
// =======================================================
//

func main() {
	mrand.Seed(time.Now().UnixNano())

	mode := flag.String("mode", "send", "Mode: send or recv")
	cfgPath := flag.String("config", "", "Path to config json (send_config.json or recv_config.json)")
	protoFlag := flag.String("proto", "all", "Protocol filter: udp|tcp|all")
	flag.Parse()

	if *cfgPath == "" {
		fmt.Fprintln(os.Stderr, "error: -config is required")
		os.Exit(1)
	}

	filter, err := proto.ParseFilter(*protoFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	ctx, cancel := util.SignalContext()
	defer cancel()

	switch strings.ToLower(*mode) {
	case "send":
		cfg, err := config.LoadSendConfig(*cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "send config error:", err)
			os.Exit(1)
		}
		ctx, cancel = applyGlobalDuration(ctx, cfg.GlobalDurationSeconds)
		defer cancel()
		if err := sender.Run(ctx, cfg, filter); err != nil {
			fmt.Fprintln(os.Stderr, "sender error:", err)
			os.Exit(1)
		}

	case "recv":
		cfg, err := config.LoadRecvConfig(*cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "recv config error:", err)
			os.Exit(1)
		}
		if err := receiver.Run(ctx, cfg, filter); err != nil {
			fmt.Fprintln(os.Stderr, "receiver error:", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintln(os.Stderr, "mode must be send or recv")
		os.Exit(1)
	}
}

func applyGlobalDuration(ctx context.Context, seconds int) (context.Context, context.CancelFunc) {
	if seconds <= 0 {
		return ctx, func() {}
	}
	ctx2, cancel2 := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	return ctx2, cancel2
}
