package container

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"example.com/mini-container/pid1"
)

// Config 描述一个容器
type Config struct {
	Args       []string
	Hostname   string
	Namespaces []string // "uts", "pid", "net", "ipc", "mnt", "user", "cgroup"
	Init       bool     // 是否适用 pid1 当 PID 1 （像 docker run --init）
}

var flags = map[string]uintptr{
	"uts": syscall.CLONE_NEWUTS,
	"pid": syscall.CLONE_NEWPID,
	"net": syscall.CLONE_NEWNET,
	"ipc": syscall.CLONE_NEWIPC,
	"mnt": syscall.CLONE_NEWNS,
}

func (c *Config) has(ns string) bool {
	for _, n := range c.Namespaces {
		if n == ns {
			return true
		}
	}
	return false
}

// Command 准备好容器的 init 进程（还没启动）。Start 之后要调用 SendConfig。
func Command(c *Config) (*exec.Cmd, *os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command("/proc/self/exe", "init")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{r} // 子进程里的 fd 3
	var cf uintptr
	for _, n := range c.Namespaces {
		f, ok := flags[n]
		if !ok {
			return nil, nil, fmt.Errorf("不支持的 namespace：%q", n)
		}
		cf |= f
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: cf}
	return cmd, w, nil
}

// SendConfig 把配置写进管道并关闭它
func SendConfig(w *os.File, c *Config) error {
	defer w.Close()
	return json.NewEncoder(w).Encode(c)
}

// Run 启动容器并等待它结束，返回退出码
func Run(c *Config) (int, error) {
	cmd, w, err := Command(c)
	if err != nil {
		return -1, err
	}
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	cmd.ExtraFiles[0].Close() // 关闭父进程的写端
	if err := SendConfig(w, c); err != nil {
		return -1, err
	}
	return ExitCode(cmd.Wait()), nil
}

// ExitCode 按 128+N 的管理解释退出状态
func ExitCode(err error) int {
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

// Init 在容器内部运行，不返回。
func Init() {
	var c Config
	if err := json.NewDecoder(os.NewFile(3, "config")).Decode(&c); err != nil {
		die("读配置", err)
	}
	if c.has("mnt") {
		if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
			die("把挂载传播改成 private", err)
		}
		if c.has("pid") {
			if err := syscall.Mount("proc", "/proc", "proc", syscall.MS_NOSUID|syscall.MS_NOEXEC|syscall.MS_NODEV, ""); err != nil {
				die("挂载 /proc", err)
			}
		}
	}
	if c.Hostname != "" && c.has("uts") {
		if err := syscall.Sethostname([]byte(c.Hostname)); err != nil {
			die("设置主机名", err)
		}
	}
	if c.Init {
		os.Exit(pid1.Run(c.Args, nil))
	}
	path, err := exec.LookPath(c.Args[0])
	if err != nil {
		die("找命令", err)
	}
	if err := syscall.Exec(path, c.Args, os.Environ()); err != nil {
		die("exec", err)
	}
}

func die(what string, err error) {
	fmt.Fprintf(os.Stderr, "init: %s: %v\n", what, err)
	os.Exit(126)
}
