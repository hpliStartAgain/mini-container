// Package proc 从 /proc 读取一个进程的信息：状态、父进程、namespace、cgroup。
package proc

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Stat 是 /proc/<pid>/stat 里面我们关心的字段
type Stat struct {
	PID   int
	Comm  string
	State string // R: Running, S: Sleeping, D: Uninterruptible sleep, T: Stopped, Z: Zombie
	PPID  int
}

// ReadStat 读取并解析 /proc/<pid>/stat 文件
func ReadStat(pid int) (Stat, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return Stat{}, err
	}
	s := string(b)
	l, r := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	f := strings.Fields(s[r+2:])
	ppid, _ := strconv.Atoi(f[1])
	return Stat{
		PID:   pid,
		Comm:  s[l+1 : r],
		State: f[0],
		PPID:  ppid,
	}, nil
}

// Namespaces 返回进程的各个Namespace （类型 -> "类型：[inode]"）
func Namespaces(pid int) map[string]string {
	out := map[string]string{}
	for _, n := range []string{"cgroup", "ipc", "mnt", "net", "pid", "user", "uts"} {
		if t, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/%s", pid, n)); err == nil {
			out[n] = t
		}
	}
	return out
}

// Cgroup 返回 /proc/<pid>/cgroup 的内容
func Cgroup(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return ""
	}
	return string(b)
}

// SameNamespaces 列出两个进程在哪些哪些 Namespace 上相同、哪些不同。
func SameNamespaces(a, b int) (same, different []string) {
	nsA := Namespaces(a)
	nsB := Namespaces(b)

	for _, n := range []string{"cgroup", "ipc", "mnt", "net", "pid", "user", "uts"} {
		if nsA[n] == nsB[n] {
			same = append(same, n)
		} else {
			different = append(different, n)
		}
	}

	return
}
