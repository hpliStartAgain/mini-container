// Package pid1 是一个极简的 init 进程，作为容器里的 PID 1，启动真正的命令，转发信号，收养并回收所有僵尸。
package pid1

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// Run 以 init 的身份运行 args，返回主子进程的退出码。
func Run(args []string, logf func(string, ...any)) int {
	sigs := make(chan os.Signal, 32)
	signal.Notify(sigs)
	p, err := os.StartProcess(lookPath(args[0]), args, &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		fmt.Fprintln(os.Stderr, "init:", err)
		return 127
	}
	child := p.Pid
	for s := range sigs {
		if s != syscall.SIGCHLD {
			if logf != nil {
				logf("init: 把 %v 转发给 PID %d", s, child)
			}
			syscall.Kill(child, s.(syscall.Signal))
			continue
		}
		for {
			var ws syscall.WaitStatus
			pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
			if pid <= 0 || err != nil {
				break
			}
			if pid != child {
				if logf != nil {
					logf("init: 回收了孤儿 PID %d", pid)
				}
				continue
			}
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
	}
	return 0
}

func lookPath(name string) string {
	if len(name) > 0 && name[0] == '/' {
		return name
	}
	for _, dir := range []string{"/bin", "usr/bin", "/sbin", "usr/local/bin"} {
		if _, err := os.Stat(dir + "/" + name); err == nil {
			return dir + "/" + name
		}
	}
	return name
}
