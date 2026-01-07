package config

import (
	"encoding/json"
	"errors"
	"os"

	"spack/internal/packet"
)

//
// =======================================================
// Раздельные конфиги: SendConfig и RecvConfig
// =======================================================
//

type SendConfig struct {
	LogIntervalSeconds    int `json:"log_interval_seconds"`
	GlobalDurationSeconds int `json:"global_duration_seconds"`

	Magic string `json:"magic"` // ровно 4 символа, напр "ERS1"

	IncludeTimestampNs bool `json:"include_timestamp_ns"`

	Targets []SendTarget `json:"targets"`
}

type SendTarget struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // udp|tcp
	Host     string `json:"host"`
	Port     int    `json:"port"`

	PayloadSize int     `json:"payload_size"`
	PayloadText string  `json:"payload_text"`
	PPS         float64 `json:"pps"`
	Workers     int     `json:"workers"`

	BindIP     string `json:"bind_ip"`
	SourcePort int    `json:"source_port"`

	PacketsCount    uint64 `json:"packets_count"`
	DurationSeconds int    `json:"duration_seconds"`

	TCPConnectTimeoutMs int `json:"tcp_connect_timeout_ms"`
	TCPWriteTimeoutMs   int `json:"tcp_write_timeout_ms"`
	TCPReconnectSeconds int `json:"tcp_reconnect_seconds"`

	TCPFraming string `json:"tcp_framing"` // fixed
}

type RecvConfig struct {
	LogIntervalSeconds int    `json:"log_interval_seconds"`
	Magic              string `json:"magic"`

	// Улучшение #1: список имён targets, чтобы receiver мог печатать target_id -> name
	KnownTargets []string `json:"known_targets"`

	Listeners []Listener `json:"listeners"`
}

type Listener struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // udp|tcp
	BindIP   string `json:"bind_ip"`
	Port     int    `json:"port"`

	TCPFraming  string `json:"tcp_framing"`  // fixed
	PayloadSize int    `json:"payload_size"` // обязателен для tcp fixed
}

func LoadSendConfig(path string) (SendConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return SendConfig{}, err
	}
	var cfg SendConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return SendConfig{}, err
	}
	if cfg.LogIntervalSeconds <= 0 {
		cfg.LogIntervalSeconds = 2
	}
	if cfg.Magic == "" {
		cfg.Magic = "ERS1"
	}
	if len(cfg.Targets) == 0 {
		return SendConfig{}, errors.New("no targets in send config")
	}
	if _, err := packet.MagicTo4(cfg.Magic); err != nil {
		return SendConfig{}, err
	}
	return cfg, nil
}

func LoadRecvConfig(path string) (RecvConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return RecvConfig{}, err
	}
	var cfg RecvConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return RecvConfig{}, err
	}
	if cfg.LogIntervalSeconds <= 0 {
		cfg.LogIntervalSeconds = 2
	}
	if cfg.Magic == "" {
		cfg.Magic = "ERS1"
	}
	if len(cfg.Listeners) == 0 {
		return RecvConfig{}, errors.New("no listeners in recv config")
	}
	if _, err := packet.MagicTo4(cfg.Magic); err != nil {
		return RecvConfig{}, err
	}
	return cfg, nil
}
