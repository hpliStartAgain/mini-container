// toolbox 是一个"多合一"的小工具（像 busybox）：静态编译后放进容器的 /bin，用符号链接 /bin/ls → toolbox 的方式提供各个命令。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var commands = map[string]func(args []string) int{}

func main() {
	name := filepath.Base(os.Args[0])
	args := os.Args[1:]
	if name == "toolbox" {
		if len(args) == 0 {
			var names []string
			for n := range commands {
				names = append(names, n)
			}
			sort.Strings(names)
			fmt.Println("用法：toolbox <命令> [参数]；命令：" + strings.Join(names, " "))
			os.Exit(0)
		}
		name, args = args[0], args[1:]
	}
	f, ok := commands[name]
	if !ok {
		fmt.Fprintf(os.Stderr, "toolbox：未知的命令 %q\n", name)
		os.Exit(127)
	}
	os.Exit(f(args))
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	return 1
}

func init() {
	// sh 命令
	commands["sh"] = func(args []string) int {
		if len(args) < 2 || args[0] != "-c" {
			fmt.Fprintln(os.Stderr, "sh：只支持 sh -c \"命令；命令\"")
			return 2
		}
		if os.Getenv("PATH") == "" {
			os.Setenv("PATH", "/bin")
		}
		code := 0
		for _, part := range strings.Split(strings.Join(args[1:], " "), ";") {
			f := strings.Fields(part)
			if len(f) == 0 {
				continue
			}
			cmd := exec.Command(f[0], f[1:]...)
			if _, builtin := commands[f[0]]; builtin {
				cmd = exec.Command("/proc/self/exe", f[1:]...)
				cmd.Args = append([]string{f[0]}, f[1:]...)
			}
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			err := cmd.Run()
			code = exitCode(err)
			if err != nil && code < 0 {
				fmt.Fprintln(os.Stderr, "sh:", err)
				code = 127
			}
		}
		return code
	}
	// echo 命令
	commands["echo"] = func(args []string) int {
		fmt.Println(strings.Join(args, " "))
		return 0
	}
	// true 命令
	commands["true"] = func(args []string) int {
		return 0
	}
	// false 命令
	commands["false"] = func(args []string) int {
		return 1
	}
	// exit 命令
	commands["exit"] = func(args []string) int {
		if len(args) == 0 {
			return 0
		}
		n, _ := strconv.Atoi(args[0])
		return n
	}
	commands["cat"] = func(args []string) int {
		for _, a := range args {
			b, err := os.ReadFile(a)
			if err != nil {
				return fail(err)
			}
			os.Stdout.Write(b)
		}
		return 0
	}
	// ls 命令
	commands["ls"] = func(args []string) int {
		long := len(args) > 0 && args[0] == "-l"
		if long {
			args = args[1:]
		}
		if len(args) == 0 {
			args = []string{"."}
		}
		for _, dir := range args {
			es, err := os.ReadDir(dir)
			if err != nil {
				return fail(err)
			}
			var names []string
			for _, e := range es {
				n := e.Name()
				if long {
					p := filepath.Join(dir, e.Name())
					if info, err := os.Lstat(p); err == nil {
						n = fmt.Sprintf("%s %8d %s", info.Mode(), info.Size(), e.Name())
						if info.Mode()&os.ModeSymlink != 0 {
							t, _ := os.Readlink(p)
							n += " -> " + t
						}
					}
				}
				names = append(names, n)
			}
			if long {
				fmt.Println(strings.Join(names, "\n"))
			} else {
				fmt.Println(strings.Join(names, " "))
			}
		}
		return 0
	}
	// hostname 命令
	commands["hostname"] = func(args []string) int {
		if len(args) > 0 {
			if err := syscall.Sethostname([]byte(args[0])); err != nil {
				return fail(fmt.Errorf("hostname: %w", err))
			}
		}
		h, _ := os.Hostname()
		fmt.Println(h)
		return 0
	}
	// id 命令
	commands["id"] = func([]string) int {
		fmt.Printf("uid=%d gid=%d\n", os.Getuid(), os.Getgid())
		return 0
	}
	// sleep 命令
	commands["sleep"] = func(args []string) int {
		d := 1.0
		if len(args) > 0 {
			d, _ = strconv.ParseFloat(args[0], 64)
		}
		time.Sleep(time.Duration(d * float64(time.Second)))
		return 0
	}
	// env 命令
	commands["env"] = func([]string) int {
		e := os.Environ()
		sort.Strings(e)
		fmt.Println(strings.Join(e, "\n"))
		return 0
	}
	// ps 命令
	commands["ps"] = func([]string) int {
		es, _ := os.ReadDir("/proc")
		var pids []int
		for _, e := range es {
			if n, err := strconv.Atoi(e.Name()); err == nil {
				pids = append(pids, n)
			}
		}
		sort.Ints(pids)
		fmt.Printf("%5s %5s %s %s\n", "PID", "PPID", "S", "COMMAND")
		for _, pid := range pids {
			b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
			if err != nil {
				continue
			}
			s := string(b)
			// 格式：pid（comm） state ppid ...; comm 里可能有空格和括号，所以找最后一个')'
			l, r := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
			comm := "[" + s[l+1:r] + "]" // 内核线程没有命令行，按照惯例显示成[名字]
			if cl, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); len(cl) > 0 {
				comm = strings.TrimSpace(strings.ReplaceAll(string(cl), "\x00", " "))
			}
			rest := strings.Fields(s[r+2:])
			fmt.Printf("%5d %5s %s %s\n", pid, rest[1], rest[0], comm)
		}
		return 0
	}
	commands["nsinfo"] = func([]string) int {
		for _, n := range []string{"mnt", "uts", "ipc", "net", "pid", "user", "cgroup"} {
			t, err := os.Readlink("/proc/self/ns/" + n)
			if err != nil {
				t = " (" + err.Error() + ") "
			}
			fmt.Printf("%-7s %s\n", n, t)
		}
		return 0
	}
	commands["mounts"] = func([]string) int {
		b, err := os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return fail(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			// mountinfo：ID 父ID 主：次 根 挂载点 选项 ... - 类型 来源 超级块选项
			f := strings.Fields(line)
			sep := 0
			for i, x := range f {
				if x == "-" {
					sep = i
				}
			}
			fmt.Printf("%-24s %-10s %s\n", f[4], f[sep+1], f[sep+2])
		}
		return 0
	}
	commands["cgroupinfo"] = func([]string) int {
		b, err := os.ReadFile("/proc/self/cgroup")
		if err != nil {
			return fail(err)
		}
		os.Stdout.Write(b)
		return 0
	}
	commands["orphan"] = func(args []string) int {
		// 启动一个 sleep 子进程，然后自己马上退出：子进程变成孤儿
		cmd := exec.Command("/proc/self/exe", "sleep", "2")
		cmd.Args[0] = "toolbox" // /proc/self/exe 里没有符号链接，显示成 "toolbox" 以便区分
		if err := cmd.Start(); err != nil {
			return fail(err)
		}
		fmt.Println(cmd.Process.Pid)
		return 0
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		ws := ee.Sys().(syscall.WaitStatus)
		if ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ws.ExitStatus()
	}
	return -1
}
