package sender

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"spack/internal/config"
	"spack/internal/packet"
	"spack/internal/pps"
	"spack/internal/proto"
	"spack/internal/stats"
	"spack/internal/util"
)

//
// =======================================================
// Sender
// =======================================================
//

func Run(ctx context.Context, cfg config.SendConfig, filter proto.Filter) error {
	m4, err := packet.MagicTo4(cfg.Magic)
	if err != nil {
		return err
	}

	global := &stats.Stats{}
	per := map[string]*stats.Stats{}
	for _, t := range cfg.Targets {
		if proto.Allowed(filter, t.Protocol) {
			per[t.Name] = &stats.Stats{}
		}
	}

	go stats.Logger(ctx, "SENDER", global, per, time.Duration(util.MaxInt(cfg.LogIntervalSeconds, 1))*time.Second)

	var wg sync.WaitGroup
	for _, t := range cfg.Targets {
		t := t
		if !proto.Allowed(filter, t.Protocol) {
			continue
		}
		if err := validateTarget(t); err != nil {
			return err
		}

		targetCtx := ctx
		if t.DurationSeconds > 0 {
			ctx2, cancel2 := context.WithTimeout(ctx, time.Duration(t.DurationSeconds)*time.Second)
			targetCtx = ctx2
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer cancel2()
				runTarget(targetCtx, cfg, m4, t, global, per[t.Name])
			}()
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			runTarget(targetCtx, cfg, m4, t, global, per[t.Name])
		}()
	}

	wg.Wait()
	return nil
}

func validateTarget(t config.SendTarget) error {
	if t.Name == "" {
		return errors.New("target.name empty")
	}
	if t.Protocol != "udp" && t.Protocol != "tcp" {
		return fmt.Errorf("target %q: protocol must be udp|tcp", t.Name)
	}
	if t.Host == "" {
		return fmt.Errorf("target %q: host empty", t.Name)
	}
	if t.Port <= 0 || t.Port > 65535 {
		return fmt.Errorf("target %q: bad port %d", t.Name, t.Port)
	}
	if t.PayloadSize <= 0 {
		return fmt.Errorf("target %q: payload_size must be >0", t.Name)
	}
	if t.Workers <= 0 {
		return fmt.Errorf("target %q: workers must be >0", t.Name)
	}
	if t.SourcePort < 0 || t.SourcePort > 65535 {
		return fmt.Errorf("target %q: bad source_port %d", t.Name, t.SourcePort)
	}
	if t.Protocol == "tcp" {
		if t.TCPFraming == "" {
			t.TCPFraming = "fixed"
		}
		if t.TCPFraming != "fixed" {
			return fmt.Errorf("target %q: only tcp_framing=fixed supported in this example", t.Name)
		}
	}
	return nil
}

func runTarget(ctx context.Context, cfg config.SendConfig, magic4 [4]byte, t config.SendTarget, global, ts *stats.Stats) {
	dst := fmt.Sprintf("%s:%d", t.Host, t.Port)
	fmt.Printf("send start: %s proto=%s dst=%s payload=%dB pps=%.2f workers=%d bind=%q:%d packets_count=%d\n",
		t.Name, t.Protocol, dst, t.PayloadSize, t.PPS, t.Workers, t.BindIP, t.SourcePort, t.PacketsCount)

	ppsPerWorker := t.PPS
	if t.PPS > 0 && t.Workers > 1 {
		ppsPerWorker = t.PPS / float64(t.Workers)
	}

	limits := []uint64(nil)
	if t.PacketsCount > 0 {
		limits = splitLimit(t.PacketsCount, t.Workers)
	}

	targetID := packet.TargetIDFromName(t.Name)

	var wg sync.WaitGroup
	for i := 0; i < t.Workers; i++ {
		workerID := uint16(i)
		limit := uint64(0)
		if limits != nil {
			limit = limits[i]
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			if t.Protocol == "udp" {
				runUDPSenderWorker(ctx, cfg, magic4, t, dst, targetID, workerID, ppsPerWorker, limit, global, ts)
			} else {
				runTCPSenderWorker(ctx, cfg, magic4, t, dst, targetID, workerID, ppsPerWorker, limit, global, ts)
			}
		}()
	}
	wg.Wait()

	fmt.Printf("send stop: %s\n", t.Name)
}

func splitLimit(total uint64, workers int) []uint64 {
	out := make([]uint64, workers)
	base := total / uint64(workers)
	rem := total % uint64(workers)
	for i := 0; i < workers; i++ {
		out[i] = base
		if rem > 0 {
			out[i]++
			rem--
		}
	}
	return out
}

func buildLocalAddr(protoName, bindIP string, port int) (net.Addr, error) {
	if bindIP == "" {
		return nil, nil
	}
	ip := net.ParseIP(bindIP)
	if ip == nil {
		return nil, fmt.Errorf("invalid bind_ip %q", bindIP)
	}
	switch protoName {
	case "udp":
		return &net.UDPAddr{IP: ip, Port: port}, nil
	case "tcp":
		return &net.TCPAddr{IP: ip, Port: port}, nil
	default:
		return nil, fmt.Errorf("unknown proto %q", protoName)
	}
}

func runUDPSenderWorker(
	ctx context.Context,
	cfg config.SendConfig,
	magic4 [4]byte,
	t config.SendTarget,
	dst string,
	targetID uint32,
	workerID uint16,
	ppsRate float64,
	limit uint64,
	global, ts *stats.Stats,
) {
	local, err := buildLocalAddr("udp", t.BindIP, t.SourcePort)
	if err != nil {
		global.AddErr(1)
		ts.AddErr(1)
		fmt.Printf("udp sender %s worker=%d localaddr error: %v\n", t.Name, workerID, err)
		return
	}

	d := net.Dialer{LocalAddr: local}
	conn, err := d.DialContext(ctx, "udp", dst)
	if err != nil {
		global.AddErr(1)
		ts.AddErr(1)
		fmt.Printf("udp sender %s worker=%d dial error: %v\n", t.Name, workerID, err)
		return
	}
	defer conn.Close()

	hLen := packet.HeaderLen(cfg.IncludeTimestampNs)
	header := make([]byte, hLen)
	payload := make([]byte, t.PayloadSize)
	packetBuf := make([]byte, hLen+t.PayloadSize)
	template := buildPayloadTemplate(t.PayloadSize, t.PayloadText)

	lim := pps.New(ppsRate)

	var seq uint64
	var sent uint64

	for {
		if ctx.Err() != nil {
			return
		}
		if limit > 0 && sent >= limit {
			return
		}
		if err := lim.Wait(ctx); err != nil {
			return
		}

		fillPayload(payload, template)
		seq++

		packet.BuildHeader(header, magic4, cfg.IncludeTimestampNs, targetID, workerID, seq, payload)
		copy(packetBuf[0:hLen], header)
		copy(packetBuf[hLen:], payload)

		n, err := conn.Write(packetBuf)
		if err != nil {
			global.AddErr(1)
			ts.AddErr(1)
			continue
		}

		sent++
		global.AddPackets(1, uint64(n))
		ts.AddPackets(1, uint64(n))
	}
}

func runTCPSenderWorker(
	ctx context.Context,
	cfg config.SendConfig,
	magic4 [4]byte,
	t config.SendTarget,
	dst string,
	targetID uint32,
	workerID uint16,
	ppsRate float64,
	limit uint64,
	global, ts *stats.Stats,
) {
	connectTimeout := time.Duration(util.MaxInt(t.TCPConnectTimeoutMs, 2000)) * time.Millisecond
	writeTimeout := time.Duration(util.MaxInt(t.TCPWriteTimeoutMs, 2000)) * time.Millisecond
	reconnectDelay := time.Duration(util.MaxInt(t.TCPReconnectSeconds, 1)) * time.Second

	local, err := buildLocalAddr("tcp", t.BindIP, t.SourcePort)
	if err != nil {
		global.AddErr(1)
		ts.AddErr(1)
		fmt.Printf("tcp sender %s worker=%d localaddr error: %v\n", t.Name, workerID, err)
		return
	}

	hLen := packet.HeaderLen(cfg.IncludeTimestampNs)
	header := make([]byte, hLen)
	payload := make([]byte, t.PayloadSize)
	msg := make([]byte, hLen+t.PayloadSize)
	template := buildPayloadTemplate(t.PayloadSize, t.PayloadText)

	lim := pps.New(ppsRate)

	var conn net.Conn
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()

	dial := func() (net.Conn, error) {
		d := net.Dialer{Timeout: connectTimeout, LocalAddr: local}
		return d.DialContext(ctx, "tcp", dst)
	}

	var seq uint64
	var sent uint64

	for {
		if ctx.Err() != nil {
			return
		}
		if limit > 0 && sent >= limit {
			return
		}

		if conn == nil {
			c, err := dial()
			if err != nil {
				global.AddErr(1)
				ts.AddErr(1)
				if !util.SleepWithContext(ctx, reconnectDelay) {
					return
				}
				continue
			}
			conn = c
		}

		if err := lim.Wait(ctx); err != nil {
			return
		}

		fillPayload(payload, template)
		seq++

		packet.BuildHeader(header, magic4, cfg.IncludeTimestampNs, targetID, workerID, seq, payload)
		copy(msg[0:hLen], header)
		copy(msg[hLen:], payload)

		_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		n, err := conn.Write(msg)
		if err != nil {
			global.AddErr(1)
			ts.AddErr(1)
			_ = conn.Close()
			conn = nil
			if !util.SleepWithContext(ctx, reconnectDelay) {
				return
			}
			continue
		}

		sent++
		global.AddPackets(1, uint64(n))
		ts.AddPackets(1, uint64(n))
	}
}

func buildPayloadTemplate(size int, text string) []byte {
	if text == "" || size <= 0 {
		return nil
	}
	src := []byte(text)
	if len(src) == 0 {
		return nil
	}
	out := make([]byte, size)
	for i := range out {
		out[i] = src[i%len(src)]
	}
	return out
}

func fillPayload(dst []byte, template []byte) {
	if template == nil {
		packet.FillRandom(dst)
		return
	}
	copy(dst, template)
}
