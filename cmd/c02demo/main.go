// c02demo：UTS 和 PID namespace、 /proc 要重新挂载、宿主机和容器里的两个 PID、 PID 1 收不到 SIGTERM、 僵尸、 --init。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"example.com/mini-container/container"
)

var tb string

// start 启动一个容器但不等待，返回它在宿主机上的进程
func start(c *container.Config) *exec.Cmd {
	cmd, w, err := container.Command(c)
	if err != nil {
		panic(err)
	}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	cmd.ExtraFiles[0].Close() // 关闭写端，子进程才能读到 EOF
	container.SendConfig(w, c)
	return cmd
}

// run 启动一个容器并等待它退出，返回退出码和错误信息
func run(c *container.Config) {
	code, err := container.Run(c)
	if err != nil {
		fmt.Println("    错误： ", err)
	}
	fmt.Printf("    退出码： %d\n", code)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		container.Init()
	}

	dir := "/tmp/minibox-demo" // 固定的路径：输出里会出现它
	os.MkdirAll(dir, 0o755)
	tb = filepath.Join(dir, "toolbox")
	b := exec.Command("go", "build", "-o", tb, "./cmd/toolbox")
	b.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := b.CombinedOutput(); err != nil {
		fmt.Println(string(out))
		os.Exit(1)
	}
	host, _ := os.Hostname()
	all := []string{"uts", "pid", "mnt", "ipc"}

	fmt.Println("== 1. UTS: 容器里改主机名 ==")
	run(&container.Config{Args: []string{tb, "sh", "-c", "hostname; hostname changed-inside"}, Hostname: "box", Namespaces: all})
	h, _ := os.Hostname()
	fmt.Printf("  宿主机的主机名没变：%v\n", h == host)

	fmt.Println("\n== 2. PID namespace, 但是没有重新挂载 /proc ==")
	// 只统计，不打印：输出的是宿主机上的全部进程
	cmd, w, _ := container.Command(&container.Config{Args: []string{tb, "sh", "-c", "ps"}, Namespaces: []string{"uts", "pid"}})
	var buf strings.Builder
	cmd.Stdout = &buf
	cmd.Start()
	cmd.ExtraFiles[0].Close()
	container.SendConfig(w, &container.Config{Args: []string{tb, "sh", "-c", "ps"}, Namespaces: []string{"uts", "pid"}})
	cmd.Wait()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")[1:]
	pid1 := strings.Fields(lines[0])
	fmt.Printf("  容器里的 ps 列出了 %d 个进程；PID 1 是容器里的 sh 吗？ %v\n", len(lines), strings.Contains(lines[0], tb))
	fmt.Printf("  第一行的 PPID 是 %s：这是宿主机的 PID 1（它的父进程是内核，记作0）\n", pid1[1])
	fmt.Println(" -> ps 读的是 /proc，而 /proc 还是宿主机 PID namespace 挂载的那个")

	fmt.Println("\n== 3. PID + mnt namespace，重新挂载 /proc ==")
	run(&container.Config{Args: []string{tb, "sh", "-c", "ps"}, Namespaces: all})

	fmt.Println("\n== 4. 同一个进程的两个 PID ==")
	cmd = start(&container.Config{Args: []string{tb, "sleep", "1"}, Namespaces: all})
	time.Sleep(200 * time.Millisecond)
	st, _ := os.ReadFile(fmt.Sprintf("/proc/%s/status", cmd.Process.Pid))
	for _, l := range strings.Split(string(st), "\n") {
		if strings.HasPrefix(l, "NSpid:") {
			f := strings.Fields(l)
			fmt.Printf("  /proc/<宿主机 PID>/status 的 NSpid 一行有 %d 个数：宿主机里是 %s，容器面是 %s\n", len(f)-1, "<宿主机PID>", f[2])
		}
	}
	cmd.Wait()

	fmt.Println("\n== 5. PID 1 和 SIGTERM ==")
	for _, useInit := range []bool{false, true} {
		cmd = start(&container.Config{Args: []string{"/bin/sleep", "30"}, Namespaces: all, Init: useInit})
		time.Sleep(300 * time.Millisecond)
		t0 := time.Now()
		syscall.Kill(cmd.Process.Pid, syscall.SIGTERM)
		done := make(chan int)
		go func() {
			done <- container.ExitCode(cmd.Wait())
		}()
		select {
		case code := <-done:
			fmt.Printf(" --init=%v: 发 SIGTERM 后 %v 内推出，退出吗 %d\n", useInit, time.Since(t0).Round(time.Second), code)
		case <-time.After(2 * time.Second):
			fmt.Printf(" --init=%v：发 SIGTERM 2 秒后还活着（/bin/sleep 当 PID 1，没有处理函数，内核不投递）", useInit)
			syscall.Kill(cmd.Process.Pid, syscall.SIGKILL)
			fmt.Printf("; 补一个 SIGKILL -> 退出码 %d \n", <-done)
		}
	}

	fmt.Println("\n== 6. 孤儿和僵尸 ==")
	script := "orphan; sleep 3; ps"
	for _, useInit := range []bool{false, true} {
		fmt.Printf("  --init=%v, sh -c %q: \n", useInit, script)
		run(&container.Config{Args: []string{tb, "sh", "-c", script}, Namespaces: all, Init: useInit})
	}
}
