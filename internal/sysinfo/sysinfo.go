// Package sysinfo reads host stats from /proc and statfs (Linux).
package sysinfo

import (
	"bufio"
	"os"
	"os/user"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Disk struct {
	Mount string `json:"mount"`
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
}

type Stats struct {
	Hostname  string    `json:"hostname"`
	OS        string    `json:"os"`
	Kernel    string    `json:"kernel"`
	User      string    `json:"user"`
	Cores     int       `json:"cores"`
	CPU       float64   `json:"cpu"` // percent, all cores
	MemTotal  uint64    `json:"memTotal"`
	MemUsed   uint64    `json:"memUsed"`
	SwapTotal uint64    `json:"swapTotal"`
	SwapUsed  uint64    `json:"swapUsed"`
	Load      [3]string `json:"load"`
	Uptime    float64   `json:"uptime"`
	NetRx     uint64    `json:"netRx"`
	NetTx     uint64    `json:"netTx"`
	Disks     []Disk    `json:"disks"`
}

type Proc struct {
	PID   int     `json:"pid"`
	Name  string  `json:"name"`
	User  string  `json:"user"`
	State string  `json:"state"`
	CPU   float64 `json:"cpu"`
	RSS   uint64  `json:"rss"`
}

var (
	mu      sync.Mutex
	lastCPU [2]uint64 // total, idle
	cpuPct  float64
)

// StartSampler samples CPU usage once per second.
func StartSampler() {
	go func() {
		for {
			t, i := readCPU()
			mu.Lock()
			if lastCPU[0] != 0 && t > lastCPU[0] {
				dt, di := float64(t-lastCPU[0]), float64(i-lastCPU[1])
				cpuPct = (dt - di) / dt * 100
			}
			lastCPU = [2]uint64{t, i}
			mu.Unlock()
			time.Sleep(time.Second)
		}
	}()
}

func readCPU() (total, idle uint64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if sc.Scan() {
		fs := strings.Fields(sc.Text())
		for k, v := range fs[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if k == 3 || k == 4 { // idle + iowait
				idle += n
			}
		}
	}
	return
}

func kv(path string) map[string]string {
	m := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	for _, l := range strings.Split(string(b), "\n") {
		if i := strings.IndexByte(l, ':'); i > 0 {
			m[l[:i]] = strings.TrimSpace(l[i+1:])
		}
	}
	return m
}

func kb(s string) uint64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.ParseUint(f[0], 10, 64)
	return n * 1024
}

func Read() Stats {
	var s Stats
	s.Hostname, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		s.User = u.Username
	}
	s.OS = "Linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "PRETTY_NAME=") {
				s.OS = strings.Trim(l[12:], `"`)
			}
		}
	}
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		s.Kernel = strings.TrimSpace(string(b))
	}
	mu.Lock()
	s.CPU = cpuPct
	mu.Unlock()

	mi := kv("/proc/meminfo")
	s.MemTotal = kb(mi["MemTotal"])
	s.MemUsed = s.MemTotal - kb(mi["MemAvailable"])
	s.SwapTotal = kb(mi["SwapTotal"])
	s.SwapUsed = s.SwapTotal - kb(mi["SwapFree"])

	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		for i := 0; i < 3 && i < len(f); i++ {
			s.Load[i] = f[i]
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		s.Uptime, _ = strconv.ParseFloat(strings.Fields(string(b))[0], 64)
	}
	if b, err := os.ReadFile("/proc/net/dev"); err == nil {
		for _, l := range strings.Split(string(b), "\n")[2:] {
			i := strings.IndexByte(l, ':')
			if i < 0 || strings.TrimSpace(l[:i]) == "lo" {
				continue
			}
			f := strings.Fields(l[i+1:])
			if len(f) >= 9 {
				rx, _ := strconv.ParseUint(f[0], 10, 64)
				tx, _ := strconv.ParseUint(f[8], 10, 64)
				s.NetRx += rx
				s.NetTx += tx
			}
		}
	}
	s.Cores = cores()
	var st syscall.Statfs_t
	if syscall.Statfs("/", &st) == nil {
		total := uint64(st.Blocks) * uint64(st.Bsize)
		s.Disks = append(s.Disks, Disk{Mount: "/", Total: total, Used: total - uint64(st.Bavail)*uint64(st.Bsize)})
	}
	return s
}

func cores() int {
	n := 0
	b, _ := os.ReadFile("/proc/cpuinfo")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "processor") {
			n++
		}
	}
	if n == 0 {
		n = 1
	}
	return n
}

var (
	pmu     sync.Mutex
	prevTck = map[int]uint64{}
	prevAt  time.Time
)

// Procs lists processes, sorted by CPU then memory. CPU% is computed from the
// delta since the previous call.
func Procs() []Proc {
	des, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	pmu.Lock()
	defer pmu.Unlock()
	now := time.Now()
	elapsed := now.Sub(prevAt).Seconds()
	const hz = 100.0
	cur := map[int]uint64{}
	var out []Proc
	users := map[string]string{}
	for _, de := range des {
		pid, err := strconv.Atoi(de.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + de.Name() + "/stat")
		if err != nil {
			continue
		}
		s := string(b)
		lp, rp := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if lp < 0 || rp < lp {
			continue
		}
		f := strings.Fields(s[rp+2:])
		if len(f) < 22 {
			continue
		}
		ut, _ := strconv.ParseUint(f[11], 10, 64)
		st, _ := strconv.ParseUint(f[12], 10, 64)
		rss, _ := strconv.ParseUint(f[21], 10, 64)
		tck := ut + st
		cur[pid] = tck
		p := Proc{PID: pid, Name: s[lp+1 : rp], State: f[0], RSS: rss * uint64(os.Getpagesize())}
		if pt, ok := prevTck[pid]; ok && elapsed > 0 && tck >= pt {
			p.CPU = float64(tck-pt) / hz / elapsed * 100
		}
		if fi, err := os.Stat("/proc/" + de.Name()); err == nil {
			if sys, ok := fi.Sys().(*syscall.Stat_t); ok {
				uid := strconv.Itoa(int(sys.Uid))
				if n, ok := users[uid]; ok {
					p.User = n
				} else if u, err := user.LookupId(uid); err == nil {
					users[uid], p.User = u.Username, u.Username
				} else {
					users[uid], p.User = uid, uid
				}
			}
		}
		out = append(out, p)
	}
	prevTck, prevAt = cur, now
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPU != out[j].CPU {
			return out[i].CPU > out[j].CPU
		}
		return out[i].RSS > out[j].RSS
	})
	return out
}
