//go:build linux

package omarchy

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// readHyprActiveOpacity asks Hyprland for decoration:active_opacity when
// running inside a Hyprland session, returning 1 otherwise.
func readHyprActiveOpacity() float32 {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return 1
	}
	out, err := exec.Command("hyprctl", "-j", "getoption", "decoration:active_opacity").Output()
	if err != nil {
		return 1
	}
	var opt struct {
		Float float64 `json:"float"`
	}
	if err := json.Unmarshal(out, &opt); err != nil || opt.Float <= 0 || opt.Float > 1 {
		return 1
	}
	return float32(opt.Float)
}

func startWatcher(onChange func()) func() {
	return watchState(live, onChange)
}

// watchState reacts to Omarchy theme switches, transparency toggle changes, and
// Hyprland config reloads using inotify and Hyprland's event socket (no polling).
func watchState(st *liveState, onChange func()) func() {
	done := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup

	// Coalesce bursty file replacements during omarchy-theme-set.
	var (
		debounceMu sync.Mutex
		debounce   *time.Timer
	)
	trigger := func() {
		debounceMu.Lock()
		defer debounceMu.Unlock()
		select {
		case <-done:
			return
		default:
		}
		if debounce != nil {
			debounce.Stop()
		}
		debounce = time.AfterFunc(40*time.Millisecond, func() {
			select {
			case <-done:
				return
			default:
			}
			if st.reload() && onChange != nil {
				onChange()
			}
		})
	}

	// 1. Watch Omarchy theme & toggle directories via kernel inotify.
	if fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK); err == nil {
		wakeR, wakeW, pipeErr := os.Pipe()
		if pipeErr != nil {
			_ = unix.Close(fd)
		} else {
			watched := map[int]string{}
			armInotifyWatches(fd, st, watched)
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer unix.Close(fd)
				defer wakeR.Close()
				runInotifyLoop(fd, int(wakeR.Fd()), st, watched, trigger)
			}()
			go func() {
				<-done
				_, _ = wakeW.Write([]byte{1})
				_ = wakeW.Close()
			}()
		}
	}

	// 2. Listen to Hyprland's event socket for configreloaded events.
	if sockPath := hyprSocket2Path(); sockPath != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runHyprSocketLoop(sockPath, done, trigger)
		}()
	}

	return func() {
		once.Do(func() {
			close(done)
			debounceMu.Lock()
			if debounce != nil {
				debounce.Stop()
			}
			debounceMu.Unlock()
			wg.Wait()
		})
	}
}

const inotifyWatchMask = unix.IN_CLOSE_WRITE | unix.IN_MOVED_TO | unix.IN_CREATE | unix.IN_DELETE | unix.IN_ATTRIB | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF

func armInotifyWatches(fd int, st *liveState, watched map[int]string) {
	st.mu.RLock()
	paths := st.paths
	st.mu.RUnlock()

	want := map[string]struct{}{}
	targets := []string{
		paths.stateDir,
		filepath.Join(paths.stateDir, "theme"),
		paths.togglesDir,
	}
	if paths.configDir != "" {
		if _, err := os.Stat(paths.configDir); err == nil {
			targets = append(targets, paths.configDir, filepath.Join(paths.configDir, "theme"))
		}
	}
	for _, target := range targets {
		if target == "" {
			continue
		}
		if anc := nearestExistingDir(target); anc != "" {
			want[anc] = struct{}{}
		}
	}
	for wd, dir := range watched {
		if _, keep := want[dir]; !keep {
			_, _ = unix.InotifyRmWatch(fd, uint32(wd))
			delete(watched, wd)
		}
	}
	have := map[string]bool{}
	for _, dir := range watched {
		have[dir] = true
	}
	for dir := range want {
		if have[dir] {
			continue
		}
		if wd, err := unix.InotifyAddWatch(fd, dir, inotifyWatchMask); err == nil {
			watched[wd] = dir
		}
	}
}

func runInotifyLoop(fd, wakeFD int, st *liveState, watched map[int]string, trigger func()) {
	buf := make([]byte, 4096)
	fds := []unix.PollFd{
		{Fd: int32(fd), Events: unix.POLLIN},
		{Fd: int32(wakeFD), Events: unix.POLLIN},
	}
	for {
		n, err := unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			return
		}
		if fds[1].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR) != 0 {
			return
		}
		if fds[0].Revents&unix.POLLIN == 0 {
			continue
		}
		nr, err := unix.Read(fd, buf)
		if err != nil {
			if err == unix.EAGAIN || err == unix.EINTR {
				continue
			}
			return
		}
		if nr <= 0 {
			continue
		}
		rearm := false
		for off := 0; off+unix.SizeofInotifyEvent <= nr; {
			ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
			if ev.Mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_IGNORED) != 0 {
				delete(watched, int(ev.Wd))
				rearm = true
			}
			if ev.Mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 {
				rearm = true
			}
			off += unix.SizeofInotifyEvent + int(ev.Len)
		}
		if rearm {
			armInotifyWatches(fd, st, watched)
		}
		trigger()
	}
}

func nearestExistingDir(path string) string {
	cur := filepath.Clean(path)
	for cur != "" && cur != string(filepath.Separator) && cur != "." {
		if info, err := os.Stat(cur); err == nil && info.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
}

func hyprSocket2Path() string {
	sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if sig == "" {
		return ""
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return ""
	}
	p := filepath.Join(runtimeDir, "hypr", sig, ".socket2.sock")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func runHyprSocketLoop(sockPath string, done <-chan struct{}, trigger func()) {
	for {
		select {
		case <-done:
			return
		default:
		}
		conn, err := net.DialTimeout("unix", sockPath, time.Second)
		if err != nil {
			select {
			case <-done:
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		closed := make(chan struct{})
		go func() {
			select {
			case <-done:
				_ = conn.Close()
			case <-closed:
			}
		}()
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "configreloaded>>") {
				trigger()
			}
		}
		close(closed)
		_ = conn.Close()
		select {
		case <-done:
			return
		case <-time.After(time.Second):
		}
	}
}
