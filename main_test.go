package main

import "testing"

const lsofFixture = `p100
cdockerd
f3
d0xaaa
n/var/run/docker.sock
f7
d0xbbb
n->0xccc
p200
cdocker
f4
d0xccc
n->0xbbb
p300
cmystery
f9
d0xeee
n->0xffff
`

func TestParseLsofAndResolve(t *testing.T) {
	all := parseLsofU(lsofFixture)
	if len(all) != 4 {
		t.Fatalf("want 4 got %d", len(all))
	}
	if all[0].State != "listening" || all[0].Path != "/var/run/docker.sock" {
		t.Errorf("listener wrong: %+v", all[0])
	}
	resolve(all)
	if all[1].PeerOf == nil || all[1].PeerOf.Proc != "docker" {
		t.Fatalf("dockerd conn should resolve to docker: %+v", all[1])
	}
	if all[2].PeerOf == nil || all[2].PeerOf.Proc != "dockerd" {
		t.Errorf("docker conn should resolve to dockerd")
	}
	if all[3].PeerOf != nil {
		t.Errorf("unknown peer should stay unresolved")
	}
}

func TestParseSS(t *testing.T) {
	out := `u_str LISTEN 0 4096 /run/docker.sock 5001  * 0 users:(("dockerd",pid=812,fd=7))
u_str ESTAB  0 0    /run/docker.sock 5002  * 5003 users:(("dockerd",pid=812,fd=9))
u_str ESTAB  0 0    * 5003  * 5002 users:(("docker",pid=4411,fd=3))
`
	all := parseSS(out)
	if len(all) != 3 {
		t.Fatalf("want 3 got %d: %+v", len(all), all)
	}
	if all[0].State != "listening" || all[0].Proc != "dockerd" || all[0].PID != "812" || all[0].FD != "7" {
		t.Errorf("listener: %+v", all[0])
	}
	resolve(all)
	if all[1].PeerOf == nil || all[1].PeerOf.Proc != "docker" || all[1].PeerOf.PID != "4411" {
		t.Errorf("peer resolution failed: %+v", all[1])
	}
	if all[2].Path != "" {
		t.Errorf("anonymous path should be empty: %q", all[2].Path)
	}
}

func TestKeepFilters(t *testing.T) {
	*listenOnly, *connOnly, *nameF, *pidF, *hideAnon = true, false, "", "", false
	defer func() { *listenOnly = false }()
	if keep(&sock{State: "connected"}) || !keep(&sock{State: "listening"}) {
		t.Error("-l filter wrong")
	}
}

func TestDedupeKey(t *testing.T) {
	all := parseLsofU("p1\ncx\nf3\nd0xa\nn/tmp/a.sock\nf4\nd0xa\nn/tmp/a.sock\n")
	if len(all) != 2 || all[0].Addr != all[1].Addr {
		t.Fatalf("fixture should hold the same socket twice: %+v", all)
	}
}

func TestCollapse(t *testing.T) {
	rows := [][]string{{"1", "a", "x"}, {"1", "a", "x"}, {"2", "b", "y"}}
	got := collapse(rows)
	if len(got) != 2 || got[0][3] != "2" || got[1][3] != "" {
		t.Fatalf("%v", got)
	}
}
