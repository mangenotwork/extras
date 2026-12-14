package service

// Minimal in-process RESP (Redis protocol v2) server used only by unit tests.
// It implements the tiny subset of commands that common/rediscmd uses so that
// the in-memory logic of this package can be exercised without a real Redis.
// This file is *test only*; no production code is touched.

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
)

type fakeRedisStore struct {
	mu   sync.Mutex
	kv   map[string]string
	sets map[string]map[string]bool
	hash map[string]map[string]string
}

func newFakeRedisStore() *fakeRedisStore {
	return &fakeRedisStore{
		kv:   make(map[string]string),
		sets: make(map[string]map[string]bool),
		hash: make(map[string]map[string]string),
	}
}

func (s *fakeRedisStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kv = make(map[string]string)
	s.sets = make(map[string]map[string]bool)
	s.hash = make(map[string]map[string]string)
}

func (s *fakeRedisStore) exists(key string) bool {
	if _, ok := s.kv[key]; ok {
		return true
	}
	if _, ok := s.sets[key]; ok {
		return true
	}
	if _, ok := s.hash[key]; ok {
		return true
	}
	return false
}

func (s *fakeRedisStore) setString(key, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kv[key] = val
}

func (s *fakeRedisStore) addSet(key string, members ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.sets[key]
	if !ok {
		m = make(map[string]bool)
		s.sets[key] = m
	}
	for _, v := range members {
		m[v] = true
	}
}

const (
	respOK      = "+OK\r\n"
	respPong    = "+PONG\r\n"
	respNil     = "$-1\r\n"
	respEmpty   = "*0\r\n"
	respErrFmt  = "-ERR %s\r\n"
	cmdNotKnown = "unknown command"
)

func respInt(n int) string { return ":" + strconv.Itoa(n) + "\r\n" }

func respBulk(v string) string { return "$" + strconv.Itoa(len(v)) + "\r\n" + v + "\r\n" }

func respArray(items []string) string {
	var b strings.Builder
	b.WriteString("*" + strconv.Itoa(len(items)) + "\r\n")
	for _, v := range items {
		b.WriteString(respBulk(v))
	}
	return b.String()
}

// exec runs one command and returns a RESP encoded reply.
func (s *fakeRedisStore) exec(args []string) string {
	cmd := strings.ToUpper(args[0])
	s.mu.Lock()
	defer s.mu.Unlock()
	switch cmd {
	case "PING":
		return respPong
	case "SELECT", "AUTH":
		return respOK
	case "SET":
		if len(args) < 3 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SET")
		}
		s.kv[args[1]] = args[2]
		return respOK
	case "SETEX":
		if len(args) < 4 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SETEX")
		}
		s.kv[args[1]] = args[3]
		return respOK
	case "SETNX":
		if len(args) < 3 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SETNX")
		}
		if s.exists(args[1]) {
			return respInt(0)
		}
		s.kv[args[1]] = args[2]
		return respInt(1)
	case "GET":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for GET")
		}
		if v, ok := s.kv[args[1]]; ok {
			return respBulk(v)
		}
		return respNil
	case "DUMP":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for DUMP")
		}
		if s.exists(args[1]) {
			return respBulk("fake-dump")
		}
		return respNil
	case "EXISTS":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for EXISTS")
		}
		if s.exists(args[1]) {
			return respInt(1)
		}
		return respInt(0)
	case "DEL":
		n := 0
		for _, k := range args[1:] {
			if s.exists(k) {
				delete(s.kv, k)
				delete(s.sets, k)
				delete(s.hash, k)
				n++
			}
		}
		return respInt(n)
	case "SADD":
		if len(args) < 3 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SADD")
		}
		m, ok := s.sets[args[1]]
		if !ok {
			m = make(map[string]bool)
			s.sets[args[1]] = m
		}
		n := 0
		for _, v := range args[2:] {
			if !m[v] {
				m[v] = true
				n++
			}
		}
		return respInt(n)
	case "SREM":
		if len(args) < 3 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SREM")
		}
		m, ok := s.sets[args[1]]
		if !ok {
			return respInt(0)
		}
		n := 0
		for _, v := range args[2:] {
			if m[v] {
				delete(m, v)
				n++
			}
		}
		return respInt(n)
	case "SMEMBERS":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SMEMBERS")
		}
		m, ok := s.sets[args[1]]
		if !ok {
			return respEmpty
		}
		items := make([]string, 0, len(m))
		for v := range m {
			items = append(items, v)
		}
		return respArray(items)
	case "SISMEMBER":
		if len(args) < 3 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SISMEMBER")
		}
		if m, ok := s.sets[args[1]]; ok && m[args[2]] {
			return respInt(1)
		}
		return respInt(0)
	case "SCARD":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for SCARD")
		}
		return respInt(len(s.sets[args[1]]))
	case "HMSET", "HSET":
		if len(args) < 4 || len(args)%2 != 0 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for "+cmd)
		}
		h, ok := s.hash[args[1]]
		if !ok {
			h = make(map[string]string)
			s.hash[args[1]] = h
		}
		for i := 2; i+1 < len(args); i += 2 {
			h[args[i]] = args[i+1]
		}
		return respOK
	case "HSETNX":
		if len(args) < 4 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for HSETNX")
		}
		h, ok := s.hash[args[1]]
		if !ok {
			h = make(map[string]string)
			s.hash[args[1]] = h
		}
		if _, has := h[args[2]]; has {
			return respInt(0)
		}
		h[args[2]] = args[3]
		return respInt(1)
	case "HGETALL":
		if len(args) < 2 {
			return fmt.Sprintf(respErrFmt, "wrong number of arguments for HGETALL")
		}
		h := s.hash[args[1]]
		items := make([]string, 0, len(h)*2)
		for k, v := range h {
			items = append(items, k, v)
		}
		return respArray(items)
	case "HDEL":
		n := 0
		if h, ok := s.hash[args[1]]; ok {
			for _, f := range args[2:] {
				if _, has := h[f]; has {
					delete(h, f)
					n++
				}
			}
		}
		return respInt(n)
	case "EXPIRE", "EXPIREAT":
		return respInt(1)
	case "TTL":
		return respInt(-1)
	default:
		return fmt.Sprintf(respErrFmt, cmdNotKnown+" "+cmd)
	}
}

type fakeRedisServer struct {
	ln    net.Listener
	store *fakeRedisStore
	mu    sync.Mutex
	conns []net.Conn
}

func newFakeRedisServer() (*fakeRedisServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &fakeRedisServer{ln: ln, store: newFakeRedisStore()}
	go s.acceptLoop()
	return s, nil
}

func (s *fakeRedisServer) acceptLoop() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns = append(s.conns, c)
		s.mu.Unlock()
		go s.serve(c)
	}
}

func (s *fakeRedisServer) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	for {
		args, err := readRedisCommand(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}
		if _, err := c.Write([]byte(s.store.exec(args))); err != nil {
			return
		}
	}
}

func (s *fakeRedisServer) hostPort() (string, string) {
	h, p, err := net.SplitHostPort(s.ln.Addr().String())
	if err != nil {
		return "127.0.0.1", "0"
	}
	return h, p
}

func (s *fakeRedisServer) Close() {
	_ = s.ln.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
}

func readRedisCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, nil
	}
	if line[0] != '*' {
		return strings.Fields(line), nil
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		hdr = strings.TrimRight(hdr, "\r\n")
		if len(hdr) == 0 || hdr[0] != '$' {
			return nil, fmt.Errorf("bad bulk header %q", hdr)
		}
		l, err := strconv.Atoi(hdr[1:])
		if err != nil {
			return nil, err
		}
		if l < 0 {
			args = append(args, "")
			continue
		}
		buf := make([]byte, l+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:l]))
	}
	return args, nil
}
