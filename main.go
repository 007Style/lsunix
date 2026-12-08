package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

const version = "1.0.0"

var toolName = "lsunix"

// ═══ MODEL ═══

type sock struct {
	PID    string
	Proc   string
	FD     string
	Addr   string // kernel address of this socket (macOS/BSD) or inode (Linux)
	Path   string // bound filesystem path, if any
	Peer   string // address of the other end
	State  string
	PeerOf *sock
}

var (
	listenOnly = flag.Bool("l", false, "only listening sockets (servers)")
	connOnly   = flag.Bool("c", false, "only connected sockets, with the process on the other end")
	nameF      = flag.String("n", "", "only sockets whose process or path contains `TEXT`")
	pidF       = flag.String("p", "", "only this `PID`")
	hideAnon   = flag.Bool("s", false, "skip anonymous sockets with no path and no resolvable peer")
)

const help = `USAGE
    lsunix [-l] [-c] [-n TEXT] [-p PID] [-s]

Shows unix-domain sockets (the local "IPC" plumbing: Docker, databases,
display servers, agents) and — the hard part — WHICH PROCESS IS ON THE
OTHER END of each connection.

OPTIONS
    -l        Only listening sockets: who is serving at which path
    -c        Only connected sockets: who is talking to whom
    -n TEXT   Process or path contains TEXT (case-insensitive)
    -p PID    Only this process (its peers are still resolved)
    -s        Hide anonymous sockets whose peer cannot be resolved
    -V / -h   Version / help

PLATFORMS
    macOS / BSD   lsof -U  (peers resolved by kernel socket address)
    Linux         ss -xap  (peers resolved by inode)
    Windows       AF_UNIX sockets are listed from the filesystem only
                  (Windows exposes no peer information)

EXAMPLES
    lsunix -l                      # every unix server and its socket path
    lsunix -c -n docker            # who is talking to Docker?
    lsunix -p 1234                 # one process and its peers`

// ═══ MACOS / BSD (lsof -U -F pcfnd) ═══

func parseLsofU(out string) []*sock {
	var res []*sock
	var pid, cmd string
	var cur *sock
	for _, ln := range strings.Split(out, "\n") {
		if len(ln) < 2 {
			continue
		}
		v := ln[1:]
		switch ln[0] {
		case 'p':
			pid = v
		case 'c':
			cmd = v
		case 'f':
			cur = &sock{PID: pid, Proc: cmd, FD: v}
			res = append(res, cur)
		case 'd':
			if cur != nil {
				cur.Addr = v
			}
		case 'n':
			if cur == nil {
				continue
			}
			if strings.HasPrefix(v, "->") {
				cur.Peer = strings.TrimPrefix(v, "->")
			} else {
				cur.Path = v
			}
		}
	}
	// lsof marks listening sockets only by having a bound path and no peer
	for _, s := range res {
		switch {
		case s.Peer != "":
			s.State = "connected"
		case s.Path != "":
			s.State = "listening"
		default:
			s.State = "unbound"
		}
	}
	return res
}

func collectLsof() []*sock {
	out, err := run(30*time.Second, "lsof", "+c", "0", "-U", "-n", "-P", "-F", "pcfnd")
	if err != nil {
		die("%v", err)
	}
	return parseLsofU(out)
}

// ═══ LINUX (ss -xap) ═══
// Netid State Recv-Q Send-Q Local-Address:Port  Peer-Address:Port  Process
// u_str ESTAB 0      0      /run/foo.sock 12345  * 12346  users:(("foo",pid=1,fd=3))

func parseSS(out string) []*sock {
	var res []*sock
	for i, ln := range strings.Split(out, "\n") {
		f := strings.Fields(ln)
		if i == 0 && len(f) > 0 && f[0] == "Netid" || len(f) < 8 {
			continue
		}
		if !strings.HasPrefix(f[0], "u_") {
			continue
		}
		s := &sock{State: strings.ToLower(f[1]), Path: f[4], Addr: f[5], Peer: f[7]}
		if f[4] == "*" {
			s.Path = ""
		}
		switch s.State {
		case "listen":
			s.State = "listening"
		case "estab":
			s.State = "connected"
		}
		if s.Peer == "0" || s.Peer == "*" {
			s.Peer = ""
		}
		// process column may be absent for other users' sockets
		rest := strings.Join(f[8:], " ")
		if j := strings.Index(rest, `(("`); j >= 0 {
			r := rest[j+3:]
			if k := strings.Index(r, `"`); k >= 0 {
				s.Proc = r[:k]
			}
			if k := strings.Index(r, "pid="); k >= 0 {
				p := r[k+4:]
				if e := strings.IndexAny(p, ",)"); e >= 0 {
					s.PID = p[:e]
				}
			}
			if k := strings.Index(r, "fd="); k >= 0 {
				p := r[k+3:]
				if e := strings.IndexAny(p, ",)"); e >= 0 {
					s.FD = p[:e]
				}
			}
		}
		res = append(res, s)
	}
	return res
}

func collectSS() []*sock {
	if !have("ss") {
		die("ss not found (install iproute2)")
	}
	out, err := run(15*time.Second, "ss", "-xapH")
	if err != nil {
		die("%v", err)
	}
	// -H removes the header; parseSS tolerates both
	return parseSS(out)
}

// ═══ PEER RESOLUTION ═══

func resolve(all []*sock) {
	byAddr := map[string]*sock{}
	for _, s := range all {
		if s.Addr != "" {
			byAddr[s.Addr] = s
		}
	}
	for _, s := range all {
		if s.Peer != "" {
			if p, ok := byAddr[s.Peer]; ok && p != s {
				s.PeerOf = p
			}
		}
	}
}

// ═══ OUTPUT ═══

func keep(s *sock) bool {
	if *listenOnly && s.State != "listening" {
		return false
	}
	if *connOnly && s.State != "connected" {
		return false
	}
	if *pidF != "" && s.PID != *pidF && (s.PeerOf == nil || s.PeerOf.PID != *pidF) {
		return false
	}
	if *hideAnon && s.Path == "" && s.PeerOf == nil {
		return false
	}
	if *nameF != "" {
		n := strings.ToLower(*nameF)
		hit := strings.Contains(strings.ToLower(s.Proc), n) || strings.Contains(strings.ToLower(s.Path), n)
		if s.PeerOf != nil && strings.Contains(strings.ToLower(s.PeerOf.Proc), n) {
			hit = true
		}
		if !hit {
			return false
		}
	}
	return true
}

func main() {
	parse(help)
	var all []*sock
	switch runtime.GOOS {
	case "darwin", "freebsd", "openbsd", "netbsd":
		if !have("lsof") {
			die("lsof not found")
		}
		all = collectLsof()
	case "linux":
		all = collectSS()
	case "windows":
		unsupported("unix-socket enumeration (Windows exposes no peer information)")
	default:
		unsupported("this platform")
	}
	resolve(all)

	var sel []*sock
	for _, s := range all {
		if keep(s) {
			sel = append(sel, s)
		}
	}
	seen := map[string]bool{}
	uniq := sel[:0]
	for _, s := range sel {
		k := s.PID + "|" + s.Addr + "|" + s.Path + "|" + s.Peer
		if s.Addr == "" || !seen[k] {
			uniq = append(uniq, s)
		}
		seen[k] = true
	}
	sel = uniq
	sort.SliceStable(sel, func(i, j int) bool {
		if sel[i].Proc != sel[j].Proc {
			return strings.ToLower(sel[i].Proc) < strings.ToLower(sel[j].Proc)
		}
		return sel[i].PID < sel[j].PID
	})
	if len(sel) == 0 {
		fmt.Fprintln(os.Stderr, toolName+": nothing matches")
		return
	}
	rows := make([][]string, 0, len(sel))
	unresolved := 0
	for _, s := range sel {
		st := s.State
		switch st {
		case "listening":
			st = green(st)
		case "connected":
			st = cyan(st)
		default:
			st = dim(st)
		}
		peer := dim("-")
		if s.PeerOf != nil {
			peer = fmt.Sprintf("%s (%s)", s.PeerOf.Proc, s.PeerOf.PID)
			if s.PeerOf.Path != "" {
				peer += " " + dim(s.PeerOf.Path)
			}
		} else if s.Peer != "" {
			peer = dim("(not visible)")
			unresolved++
		}
		path := s.Path
		if path == "" {
			path = dim("(anonymous)")
		}
		rows = append(rows, []string{s.PID, trunc(s.Proc, 24), st, trunc(path, 70), peer})
	}
	rows = collapse(rows)
	table([]string{"PID", "PROCESS", "STATE", "PATH", "TALKING TO", "×"}, rows, map[int]bool{0: true, 5: true})
	if unresolved > 0 {
		fmt.Fprintf(os.Stderr, "\n%d connection(s) go to a process you cannot see; run with sudo to resolve more.\n", unresolved)
	}
}

// collapse merges rows that look identical (same process, state, path and peer —
// typically several sockets bound to one path) and appends a count column.
func collapse(rows [][]string) [][]string {
	idx := map[string]int{}
	var out [][]string
	var counts []int
	for _, r := range rows {
		k := strings.Join(r, "\x00")
		if i, ok := idx[k]; ok {
			counts[i]++
			continue
		}
		idx[k] = len(out)
		out = append(out, r)
		counts = append(counts, 1)
	}
	for i := range out {
		c := ""
		if counts[i] > 1 {
			c = fmt.Sprintf("%d", counts[i])
		}
		out[i] = append(out[i], c)
	}
	return out
}
