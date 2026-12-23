// Package inspect defines the complete readonly query allowlist.
package inspect

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var Kinds = []string{"system", "cpu", "memory", "disk", "network", "service"}
var serviceName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.@-]{0,127}$")

func Query(kind, name string) (string, error) {
	switch kind {
	case "system":
		return "uname -srmn && cat /proc/uptime", nil
	case "cpu":
		return "getconf _NPROCESSORS_ONLN && cat /proc/loadavg", nil
	case "memory":
		return "LC_ALL=C free -b", nil
	case "disk":
		return "LC_ALL=C df -Pk", nil
	case "network":
		return "cat /proc/net/dev", nil
	case "service":
		if serviceName.MatchString(name) {
			return "systemctl show --no-pager --property=ActiveState,SubState -- " + name, nil
		}
	}
	return "", errors.New("未知查询或服务名无效")
}
func Parse(kind, raw string) (map[string]any, error) {
	bad := errors.New("无法解析巡检结果")
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	v := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return nil, bad
	}
	switch kind {
	case "disk":
		var disks []map[string]any
		for i, line := range lines {
			if i == 0 {
				continue
			}
			f := strings.Fields(line)
			if len(f) < 6 || !strings.HasSuffix(f[4], "%") {
				return nil, bad
			}
			n, e := strconv.Atoi(strings.TrimSuffix(f[4], "%"))
			if e != nil || n < 0 {
				return nil, bad
			}
			m := strings.Join(f[5:], " ")
			d := map[string]any{"mount": m, "usage_percent": n}
			for j, k := range []string{"total_kib", "used_kib", "available_kib"} {
				x, e := strconv.ParseInt(f[j+1], 10, 64)
				if e != nil {
					return nil, bad
				}
				d[k] = x
			}
			disks = append(disks, d)
			if m == "/" {
				v["usage_percent"] = n
			}
		}
		if len(disks) == 0 {
			return nil, bad
		}
		v["disks"] = disks
	case "cpu", "system":
		if len(lines) < 2 {
			return nil, bad
		}
		f := strings.Fields(lines[1])
		if len(f) < 1 {
			return nil, bad
		}
		if kind == "cpu" {
			n, e := strconv.Atoi(strings.TrimSpace(lines[0]))
			if e != nil || len(f) < 3 {
				return nil, bad
			}
			v["cores"] = n
			v["load_average"] = f[:3]
		} else {
			v["system"] = lines[0]
			v["uptime_seconds"] = f[0]
		}
	case "network", "memory":
		rows := map[string]any{}
		for _, line := range lines {
			a, b, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			f := strings.Fields(b)
			j := 2
			keys := []string{"total_bytes", "used_bytes", "free_bytes"}
			if kind == "network" {
				j = 8
				keys = []string{"rx_bytes", "tx_bytes"}
			}
			if len(f) <= j {
				return nil, bad
			}
			row := map[string]uint64{}
			for i, k := range keys {
				idx := i
				if kind == "network" {
					idx *= 8
				}
				x, e := strconv.ParseUint(f[idx], 10, 64)
				if e != nil {
					return nil, bad
				}
				row[k] = x
			}
			rows[strings.TrimSpace(a)] = row
		}
		if len(rows) == 0 {
			return nil, bad
		}
		v[kind] = rows
	case "service":
		for _, l := range lines {
			k, x, ok := strings.Cut(l, "=")
			if ok && (k == "ActiveState" || k == "SubState") {
				v[k] = x
			}
		}
		if v["ActiveState"] == nil {
			return nil, bad
		}
	default:
		return nil, bad
	}
	return v, nil
}
