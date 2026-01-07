package receiver

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"spack/internal/config"
	"spack/internal/packet"
	"spack/internal/proto"
	"spack/internal/stats"
	"spack/internal/util"
)

//
// =======================================================
// Receiver (UDP/TCP fixed framing) + Улучшения
// =======================================================
//

type flowKey struct {
	TargetID uint32
	WorkerID uint16
}

type flowState struct {
	lastSeq uint64
	inited  bool
}

// updateSeqStats — Улучшение #2: reordered + duplicates (и lost)
// Логика:
// - если seq == last+1 => ок
// - если seq > last+1  => потеря (lost += seq-(last+1)), last=seq
// - если seq == last   => duplicate
// - если seq < last    => reordered
func updateSeqStats(st *flowState, seq uint64, sLocal, sGlobal *stats.Stats) {
	if !st.inited {
		st.lastSeq = seq
		st.inited = true
		return
	}

	if seq == st.lastSeq+1 {
		st.lastSeq = seq
		return
	}

	if seq > st.lastSeq+1 {
		lost := seq - (st.lastSeq + 1)
		sLocal.AddLost(lost)
		sGlobal.AddLost(lost)
		st.lastSeq = seq
		return
	}

	// seq <= lastSeq
	if seq == st.lastSeq {
		sLocal.AddDup(1)
		sGlobal.AddDup(1)
		return
	}

	// seq < lastSeq
	sLocal.AddReordered(1)
	sGlobal.AddReordered(1)
	// lastSeq не меняем: это “поздний” пакет
}

func Run(ctx context.Context, cfg config.RecvConfig, filter proto.Filter) error {
	m4, err := packet.MagicTo4(cfg.Magic)
	if err != nil {
		return err
	}

	// Улучшение #1: построить map[target_id]name и распечатать
	tidToName := make(map[uint32]string, len(cfg.KnownTargets))
	for _, name := range cfg.KnownTargets {
		id := packet.TargetIDFromName(name)
		tidToName[id] = name
	}
	if len(tidToName) > 0 {
		fmt.Println("known target_id -> name:")
		for id, name := range tidToName {
			fmt.Printf("  - %d -> %s\n", id, name)
		}
	}

	global := &stats.Stats{}
	per := map[string]*stats.Stats{}
	for _, l := range cfg.Listeners {
		if proto.Allowed(filter, l.Protocol) {
			per[l.Name] = &stats.Stats{}
		}
	}

	go stats.Logger(ctx, "RECEIVER", global, per, time.Duration(util.MaxInt(cfg.LogIntervalSeconds, 1))*time.Second)

	var wg sync.WaitGroup
	for _, l := range cfg.Listeners {
		l := l
		if !proto.Allowed(filter, l.Protocol) {
			continue
		}
		if err := validateListener(l); err != nil {
			return err
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Protocol == "udp" {
				runUDPListener(ctx, m4, l, tidToName, global, per[l.Name])
			} else {
				runTCPListenerFixed(ctx, m4, l, tidToName, global, per[l.Name])
			}
		}()
	}
	wg.Wait()
	return nil
}

func validateListener(l config.Listener) error {
	if l.Name == "" {
		return errors.New("listener.name empty")
	}
	if l.Protocol != "udp" && l.Protocol != "tcp" {
		return fmt.Errorf("listener %q: protocol must be udp|tcp", l.Name)
	}
	if l.BindIP == "" {
		l.BindIP = "0.0.0.0"
	}
	if l.Port <= 0 || l.Port > 65535 {
		return fmt.Errorf("listener %q: bad port %d", l.Name, l.Port)
	}
	if l.Protocol == "tcp" {
		if l.TCPFraming == "" {
			l.TCPFraming = "fixed"
		}
		if l.TCPFraming != "fixed" {
			return fmt.Errorf("listener %q: only tcp_framing=fixed supported", l.Name)
		}
		if l.PayloadSize <= 0 {
			return fmt.Errorf("listener %q: payload_size required for tcp fixed", l.Name)
		}
	}
	return nil
}

func runUDPListener(ctx context.Context, magic4 [4]byte, l config.Listener, tidToName map[uint32]string, global, ls *stats.Stats) {
	addr := fmt.Sprintf("%s:%d", l.BindIP, l.Port)
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		global.AddErr(1)
		ls.AddErr(1)
		fmt.Printf("udp listen %s resolve error: %v\n", l.Name, err)
		return
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		global.AddErr(1)
		ls.AddErr(1)
		fmt.Printf("udp listen %s error: %v\n", l.Name, err)
		return
	}
	defer conn.Close()

	fmt.Printf("recv udp start: %s addr=%s\n", l.Name, addr)

	buf := make([]byte, 65535)

	flows := make(map[flowKey]*flowState)
	var mu sync.Mutex

	// Чтобы не спамить логом, покажем неизвестный target_id только 1 раз
	unknownPrinted := make(map[uint32]bool)

	for {
		if ctx.Err() != nil {
			return
		}

		_ = conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			global.AddErr(1)
			ls.AddErr(1)
			continue
		}

		h, perr := packet.ParseHeader(buf[:n], magic4)
		if perr != nil {
			if strings.Contains(perr.Error(), "bad magic") {
				ls.AddBadMagic(1)
				global.AddBadMagic(1)
			} else {
				ls.AddErr(1)
				global.AddErr(1)
			}
			continue
		}

		// target_id -> name
		if _, ok := tidToName[h.TargetID]; !ok && len(tidToName) > 0 {
			ls.AddUnknownTID(1)
			global.AddUnknownTID(1)
			if !unknownPrinted[h.TargetID] {
				unknownPrinted[h.TargetID] = true
				fmt.Printf("recv udp %s: unknown target_id=%d (add it to known_targets to see name)\n", l.Name, h.TargetID)
			}
		}

		if int(h.HeaderSize)+int(h.PayloadLen) > n {
			ls.AddErr(1)
			global.AddErr(1)
			continue
		}

		payload := buf[h.HeaderSize : h.HeaderSize+int(h.PayloadLen)]
		if crc32.ChecksumIEEE(payload) != h.CRC32 {
			ls.AddBadCRC(1)
			global.AddBadCRC(1)
			continue
		}

		k := flowKey{TargetID: h.TargetID, WorkerID: h.WorkerID}
		mu.Lock()
		st := flows[k]
		if st == nil {
			st = &flowState{}
			flows[k] = st
		}
		updateSeqStats(st, h.Seq, ls, global)
		mu.Unlock()

		ls.AddPackets(1, uint64(n))
		global.AddPackets(1, uint64(n))
	}
}

func runTCPListenerFixed(ctx context.Context, magic4 [4]byte, l config.Listener, tidToName map[uint32]string, global, ls *stats.Stats) {
	addr := fmt.Sprintf("%s:%d", l.BindIP, l.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		global.AddErr(1)
		ls.AddErr(1)
		fmt.Printf("tcp listen %s error: %v\n", l.Name, err)
		return
	}
	defer ln.Close()

	fmt.Printf("recv tcp start: %s addr=%s framing=fixed payload=%d\n", l.Name, addr, l.PayloadSize)

	flows := make(map[flowKey]*flowState)
	var mu sync.Mutex

	var wg sync.WaitGroup
	for {
		if ctx.Err() != nil {
			wg.Wait()
			return
		}

		_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(1 * time.Second))
		c, err := ln.Accept()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			global.AddErr(1)
			ls.AddErr(1)
			continue
		}

		wg.Add(1)
		go func(conn net.Conn) {
			defer wg.Done()
			defer conn.Close()
			handleTCPConnFixed(ctx, magic4, l, tidToName, conn, global, ls, flows, &mu)
		}(c)
	}
}

func handleTCPConnFixed(
	ctx context.Context,
	magic4 [4]byte,
	l config.Listener,
	tidToName map[uint32]string,
	conn net.Conn,
	global, ls *stats.Stats,
	flows map[flowKey]*flowState,
	mu *sync.Mutex,
) {
	headerBuf := make([]byte, 40)
	base := headerBuf[:32]
	payloadBuf := make([]byte, l.PayloadSize)
	unknownPrinted := make(map[uint32]bool)

	for {
		if ctx.Err() != nil {
			return
		}

		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, err := io.ReadFull(conn, base)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}

		// Быстрая проверка magic/ver/hdrLen
		if base[0] != magic4[0] || base[1] != magic4[1] || base[2] != magic4[2] || base[3] != magic4[3] {
			ls.AddBadMagic(1)
			global.AddBadMagic(1)
			return // поток съехал
		}
		if base[4] != packet.HeaderVer {
			ls.AddErr(1)
			global.AddErr(1)
			return
		}
		hLen := int(binary.LittleEndian.Uint16(base[6:8]))
		if hLen != 32 && hLen != 40 {
			ls.AddErr(1)
			global.AddErr(1)
			return
		}

		fullHeader := headerBuf[:hLen]
		if hLen == 40 {
			rest := fullHeader[32:40]
			_, err := io.ReadFull(conn, rest)
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				return
			}
		}

		h, perr := packet.ParseHeader(fullHeader, magic4)
		if perr != nil {
			if strings.Contains(perr.Error(), "bad magic") {
				ls.AddBadMagic(1)
				global.AddBadMagic(1)
			} else {
				ls.AddErr(1)
				global.AddErr(1)
			}
			return
		}

		// target_id -> name
		if _, ok := tidToName[h.TargetID]; !ok && len(tidToName) > 0 {
			ls.AddUnknownTID(1)
			global.AddUnknownTID(1)
			if !unknownPrinted[h.TargetID] {
				unknownPrinted[h.TargetID] = true
				fmt.Printf("recv tcp %s: unknown target_id=%d (add it to known_targets to see name)\n", l.Name, h.TargetID)
			}
		}

		if int(h.PayloadLen) != l.PayloadSize {
			ls.AddErr(1)
			global.AddErr(1)
			return
		}

		_, err = io.ReadFull(conn, payloadBuf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}

		if crc32.ChecksumIEEE(payloadBuf) != h.CRC32 {
			ls.AddBadCRC(1)
			global.AddBadCRC(1)
			continue
		}

		k := flowKey{TargetID: h.TargetID, WorkerID: h.WorkerID}
		mu.Lock()
		st := flows[k]
		if st == nil {
			st = &flowState{}
			flows[k] = st
		}
		updateSeqStats(st, h.Seq, ls, global)
		mu.Unlock()

		ls.AddPackets(1, uint64(hLen+l.PayloadSize))
		global.AddPackets(1, uint64(hLen+l.PayloadSize))
	}
}
