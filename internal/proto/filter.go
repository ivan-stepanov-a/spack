package proto

import (
	"fmt"
	"strings"
)

//
// =======================================================
// Фильтр протокола через флаг -proto udp|tcp|all
// =======================================================
//

type Filter int

const (
	All Filter = iota
	UDP
	TCP
)

func ParseFilter(s string) (Filter, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "all", "":
		return All, nil
	case "udp":
		return UDP, nil
	case "tcp":
		return TCP, nil
	default:
		return All, fmt.Errorf("invalid -proto %q (use udp|tcp|all)", s)
	}
}

func Allowed(filter Filter, proto string) bool {
	switch filter {
	case All:
		return true
	case UDP:
		return strings.ToLower(proto) == "udp"
	case TCP:
		return strings.ToLower(proto) == "tcp"
	default:
		return true
	}
}
