package ipc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Request struct {
	Cmd string `json:"cmd"`
	Arg string `json:"arg,omitempty"`
}

type StatusInfo struct {
	State       string  `json:"state"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	SourceType  string  `json:"source_type"`
	PositionSec int     `json:"position_sec"`
	DurationSec int     `json:"duration_sec"`
	Volume      float64 `json:"volume"`
	Shuffle     bool    `json:"shuffle"`
	Repeat      string  `json:"repeat"`
}

type Response struct {
	OK     bool        `json:"ok"`
	Error  string      `json:"error,omitempty"`
	Status *StatusInfo `json:"status,omitempty"`
}

type Handler func(req Request) Response

func DefaultSocketPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "ciel.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("ciel-%d.sock", os.Getuid()))
}

type Server struct {
	path     string
	listener net.Listener
	handler  Handler
}

func StartServer(sockPath string, handler Handler) (*Server, error) {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	_ = os.Remove(sockPath)
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(sockPath, 0o600)

	s := &Server{path: sockPath, listener: ln, handler: handler}
	go s.serve()
	return s, nil
}

func (s *Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}
	var req Request
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{OK: false, Error: "invalid request"})
		return
	}
	req.Cmd = strings.ToLower(strings.TrimSpace(req.Cmd))
	resp := Response{OK: false, Error: "no handler"}
	if s.handler != nil {
		resp = s.handler(req)
	}
	_ = json.NewEncoder(conn).Encode(resp)
}

func (s *Server) Close() {
	if s == nil {
		return
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.path != "" {
		_ = os.Remove(s.path)
	}
}

func Send(sockPath string, req Request) (Response, error) {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("connect to ciel (%s): %w", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	b, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return Response{}, err
	}

	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return Response{}, err
	}
	return resp, nil
}
