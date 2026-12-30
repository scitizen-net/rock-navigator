package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func xCookie(displayNumber string) (string, []byte) {
	file := os.Getenv("XAUTHORITY")
	if file == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", nil
		}
		file = filepath.Join(home, ".Xauthority")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", nil
	}
	hostname, _ := os.Hostname()
	best := -1
	var cookie []byte
	at := 0
	for at+2 <= len(data) {
		family := binary.BigEndian.Uint16(data[at:])
		at += 2
		fields := make([][]byte, 4)
		valid := true
		for i := range fields {
			if at+2 > len(data) {
				valid = false
				break
			}
			count := int(binary.BigEndian.Uint16(data[at:]))
			at += 2
			if at+count > len(data) {
				valid = false
				break
			}
			fields[i] = data[at : at+count]
			at += count
		}
		if !valid {
			break
		}
		if string(fields[2]) != "MIT-MAGIC-COOKIE-1" || string(fields[1]) != displayNumber || len(fields[3]) != 16 {
			continue
		}
		score := -1
		switch family {
		case 256:
			if string(fields[0]) == hostname || len(fields[0]) == 0 {
				score = 3
			}
		case 0: // FamilyInternet, but only the local X socket/loopback is dialed.
			if len(fields[0]) == 4 && bytes.Equal(fields[0], []byte{127, 0, 0, 1}) {
				score = 2
			}
		case 65535:
			score = 1
		}
		if score > best {
			best, cookie = score, append([]byte(nil), fields[3]...)
		}
	}
	if best < 0 {
		return "", nil
	}
	return "MIT-MAGIC-COOKIE-1", cookie
}

func dialXDisplay(display string) (net.Conn, string, error) {
	if display == "" {
		return nil, "", errors.New("DISPLAY is unset (headless session or Wayland without XWayland)")
	}
	colon := strings.LastIndex(display, ":")
	if colon < 0 {
		return nil, "", fmt.Errorf("invalid DISPLAY %q", display)
	}
	displayHost, screenInfo := display[:colon], display[colon+1:]
	num := strings.SplitN(screenInfo, ".", 2)[0]
	port, err := strconv.Atoi(num)
	if err != nil || port < 0 || port > 65535 {
		return nil, "", fmt.Errorf("invalid DISPLAY number %q", num)
	}
	switch displayHost {
	case "", "unix", "localhost", "127.0.0.1":
		conn, err := net.DialTimeout("unix", fmt.Sprintf("/tmp/.X11-unix/X%d", port), 2*time.Second)
		if err == nil {
			return conn, num, nil
		}
		// Local TCP is supported for installations with no Unix socket.
		if displayHost == "localhost" || displayHost == "127.0.0.1" {
			conn, tcpErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(6000+port)), 2*time.Second)
			if tcpErr == nil {
				return conn, num, nil
			}
		}
		return nil, "", err
	default:
		// Do not send an unencrypted Xauthority cookie to an arbitrary host.
		return nil, "", errors.New("remote DISPLAY is not supported for credential safety")
	}
}
