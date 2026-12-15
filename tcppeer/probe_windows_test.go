//go:build windows

package tcppeer

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func ft(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }

func nowPrecise() int64 {
	var f windows.Filetime
	windows.GetSystemTimePreciseAsFileTime(&f)
	return ft(f)
}

func rows(t *testing.T, what string, conn *net.TCPConn) {
	local, _ := loopbackAddr(conn.LocalAddr())
	peer, _ := loopbackAddr(conn.RemoteAddr())
	found := ""
	for _, l := range []layout{layoutIPv4, layoutIPv6} {
		table, err := readTable(l.family)
		if err != nil {
			t.Error(err)
			continue
		}
		all, _ := parseTable(table, l)
		for _, s := range all {
			if s.local == peer && s.remote == local {
				found += fmt.Sprintf(" [state %d pid %d created %d]", s.state, s.pid, s.created)
			}
		}
	}
	id, err := UserID(conn)
	t.Logf("%-40s own pid %d rows%s => named %v %v", what, os.Getpid(), found, id != "", err)
}

func TestProbe(t *testing.T) {
	exe, _ := os.Executable()
	for _, addr := range []string{"127.0.0.1", "::1"} {
		l := listen(t, "tcp", net.JoinHostPort(addr, "0"))
		c, s := connect(t, l, addr, nil)
		rows(t, addr+" established", s)
		_ = c.CloseWrite()
		for i := range 5 {
			rows(t, fmt.Sprint(addr, " half closed ", i), s)
			time.Sleep(50 * time.Millisecond)
		}
		_ = c.Close()
		for i := range 4 {
			rows(t, fmt.Sprint(addr, " closed after half close ", i), s)
			time.Sleep(50 * time.Millisecond)
		}
		c, s = connect(t, l, addr, nil)
		_ = c.Close()
		for i := range 4 {
			rows(t, fmt.Sprint(addr, " closed ", i), s)
			time.Sleep(50 * time.Millisecond)
		}
		for _, hold := range []bool{true, false} {
			cmd := exec.Command(exe, "-tcppeer.end", "-tcppeer.dial", l.Addr().String())
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			pid := cmd.Process.Pid
			h := openToWait(t, cmd)
			s = accept(t, l)
			_ = cmd.Wait()
			if !hold {
				_ = windows.CloseHandle(h)
			}
			for i := range 4 {
				rows(t, fmt.Sprint(addr, " process ", pid, " ended, handle held ", hold, " ", i), s)
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

func TestProbeClocks(t *testing.T) {
	l := listen(t, "tcp4", "127.0.0.1:0")
	exe, _ := os.Executable()
	for i := range 25 {
		before := nowPrecise()
		c, s := connect(t, l, "127.0.0.1", nil)
		after := nowPrecise()
		local, _ := loopbackAddr(s.LocalAddr())
		peer, _ := loopbackAddr(s.RemoteAddr())
		sock, err := lookup(local, peer)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.Close()
		_ = s.Close()
		cmd := exec.Command(exe, "-test.run=^$")
		pBefore := nowPrecise()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		pAfter := nowPrecise()
		h, _ := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
		var cr, ex, k, u windows.Filetime
		_ = windows.GetProcessTimes(h, &cr, &ex, &k, &u)
		_ = windows.CloseHandle(h)
		_ = cmd.Wait()
		t.Logf("%d socket created-before %d after-created %d | process created-before %d after-created %d (100ns)",
			i, sock.created-before, after-sock.created, ft(cr)-pBefore, pAfter-ft(cr))
	}
}

// TestProbeReuse spawns processes until one takes the ID of the ended peer.
func TestProbeReuse(t *testing.T) {
	l := listen(t, "tcp4", "127.0.0.1:0")
	exe, _ := os.Executable()
	reused := 0
	for range 20 {
		cmd := exec.Command(exe, "-tcppeer.end", "-tcppeer.dial", l.Addr().String())
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		pid := cmd.Process.Pid
		s := accept(t, l)
		_ = cmd.Wait()
		for n := range 40 {
			next := exec.Command("ping", "-n", "30", "127.0.0.1")
			if err := next.Start(); err != nil {
				t.Fatal(err)
			}
			same := next.Process.Pid == pid
			if same {
				reused++
				rows(t, fmt.Sprint("pid ", pid, " reused after ", n+1), s)
			}
			_ = next.Process.Kill()
			_ = next.Wait()
			if same {
				break
			}
		}
	}
	t.Logf("reused %d of 20", reused)
}
