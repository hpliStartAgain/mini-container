// c01demo：容器之前的"普通进程"：静态链接、namespace 和 cgroup 的继承、退出码和信号、僵尸、孤儿和 subreaper。
package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"example.com/mini-container/proc"
)

// exitCode 按 shell 的规则返回退出码和错误信息：被信号 N 杀死 -> 128+N，正常退出 -> 退出码
func exitCode(err error) (int, string) {
	if err == nil {
		return 0, "正常退出"
	}
	ws := err.(*exec.ExitError).Sys().(syscall.WaitStatus)
	if ws.Signaled() {
		return 128 + int(ws.Signal()), "被信号 " + ws.Signal().String() + " 杀死"
	}
	return ws.ExitStatus(), "exit(" + fmt.Sprint(ws.ExitStatus()) + ")"
}

func main() {
	dir, _ := os.MkdirTemp("", "c01")
	defer os.RemoveAll(dir)
	tb := filepath.Join(dir, "toolbox")

	fmt.Println("==== 1. 静态编译 toolbox ====")
	build := exec.Command("go", "build", "-o", tb, "./cmd/toolbox")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Println(string(out), err)
		os.Exit(1)
	}
	f, _ := elf.Open(tb)
	interp := "无（静态链接，不需要动态链接和 libc）"
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			interp = "有"
		}
	}
	f.Close()
	fmt.Println("   toolbox 的 PT_INTERP：", interp)
	sh, _ := elf.Open("/bin/sh")
	for _, p := range sh.Progs {
		if p.Type == elf.PT_INTERP {
			b := make([]byte, p.Filesz)
			p.ReadAt(b, 0)
			fmt.Println("    对比 /bin/sh 的 PT_INTERP：", strings.TrimRight(string(b), "\x00"), "（放进空目录就跑不起来）")
		}
	}
	sh.Close()

	fmt.Println("\n=== 2. 子进程继承父进程的一切 ===")
	child := exec.Command(tb, "sleep", "5")
	child.Start()
	time.Sleep(1 * time.Second)
	same, diff := proc.SameNamespaces(os.Getpid(), child.Process.Pid)
	fmt.Println("    和父进程相同的 namespace：", same)
	fmt.Println("    和父进程不同的 namespace：", diff)
	fmt.Println("    cgroup 相同：", proc.Cgroup(os.Getpid()) == proc.Cgroup(child.Process.Pid))
	st, _ := proc.ReadStat(child.Process.Pid)
	fmt.Printf("    /proc/<pid>/stat：comm=%s state=%s ppid 是演示进程自己：%v\n", st.Comm, st.State, st.PPID == os.Getpid())

	fmt.Println("\n=== 3. 退出码和信号 ===")
	for _, c := range []struct {
		args []string
		sig  syscall.Signal
	}{{[]string{"exit", "3"}, 0}, {[]string{"sleep", "5"}, syscall.SIGTERM}, {[]string{"sleep", "5"}, syscall.SIGKILL}} {
		cmd := exec.Command(tb, c.args...)
		cmd.Start()
		if c.sig != 0 {
			time.Sleep(50 * time.Millisecond)
			cmd.Process.Signal(c.sig)
		}
		code, why := exitCode(cmd.Wait())
		fmt.Printf("    toolbox %-8s -> %s，退出码 %d\n", strings.Join(c.args, " "), why, code)
	}
	child.Process.Kill()
	child.Wait()

	fmt.Println("\n=== 4. 僵尸：子进程退出了，父进程还没 wait ===")
	z := exec.Command(tb, "true")
	z.Start()
	time.Sleep(200 * time.Millisecond)
	st, _ = proc.ReadStat(z.Process.Pid)
	fmt.Printf("  wait 之前：state=%s（Z = 僵尸：进程已经结束，但退出状态还等着父进程来取）\n", st.State)
	z.Wait()
	_, err := proc.ReadStat(z.Process.Pid)
	fmt.Println("  wait之后：/proc/<pid> 还在吗？", err == nil)

	fmt.Println("\n=== 5. 孤儿：父进程先退出，子进程被谁收养？ ===")
	// PR_SET_CHILD_SUBREAPER: 我的后代变成孤儿时，交给我而不是 PID 1
	syscall.RawSyscall(syscall.SYS_PRCTL, 36 /* PR_SET_CHILD_SUBREAPER */, 1, 0)
	out, _ := exec.Command(tb, "orphan").Output()
	var opid int
	fmt.Sscan(string(out), &opid)
	time.Sleep(100 * time.Millisecond)
	st, _ = proc.ReadStat(opid)
	fmt.Printf("  orphan 启动的 sleep 现在的父进程是演示进程自己：%v（因为演示进程是 subreaper）\n", st.PPID == os.Getpid())
	var ws syscall.WaitStatus
	wpid, _ := syscall.Wait4(opid, &ws, 0, nil)
	fmt.Printf("  演示进程 wait 到了它：%v，退出码 %d\n", opid == wpid, ws.ExitStatus())
}
