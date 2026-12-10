// minibox 是这门课的容器运行时的命令行
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"example.com/mini-container/container"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		container.Init() // 容器内部：不返回
	}
	if len(os.Args) < 2 || os.Args[1] != "run" {
		fmt.Fprintln(os.Stderr, "用法：minibox run [--hostname 名字] [--ns uts,pid,mnt,ipc] [--init] -- 命令 [参数]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	hostname := fs.String("hostname", "", "容器的主机名")
	ns := fs.String("ns", "uts,pid,mnt,ipc", "要新建的 namespace，逗号分隔")
	init := fs.Bool("init", false, "用一个极简的 init 当 PID 1")
	fs.Parse(os.Args[2:])
	c := &container.Config{Args: fs.Args(), Hostname: *hostname, Namespaces: strings.Split(*ns, ","), Init: *init}
	if len(c.Args) == 0 {
		fmt.Fprintln(os.Stderr, "minibox: 缺少命令")
		os.Exit(2)
	}
	code, err := container.Run(c)
	if err != nil {
		fmt.Fprintln(os.Stderr, "minibox: ", err)
		os.Exit(125)
	}
	os.Exit(code)
}
