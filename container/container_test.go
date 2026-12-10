package container

import (
	"os"
	"testing"
)

// 测试二进制也要能当容器的 init: Command 执行的是 /proc/self/exe init
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		Init()
	}
	os.Exit(m.Run())
}

func TestHostnameAndPID1(t *testing.T) {
	code, err := Run(&Config{Args: []string{"/bin/sh", "-c", `[ "$(hostname)" = t ] && [ $$ = 1 ]`}, Hostname: "t", Namespaces: []string{"uts", "pid", "mnt"}})
	if err != nil || code != 0 {
		t.Fatal("容器里主机名应该是 t、 shell 应该是 PID 1", code, err)
	}
}
