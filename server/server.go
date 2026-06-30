package server

import (
	"log"
	"net"
)

// Server listens for client connections.
type Server struct {
	engine *Engine
	addr   string
}

func New(addr string) *Server {
	return &Server{engine: NewEngine(), addr: addr}
}

// ListenAndServe blocks, accepting connections until the listener errors.
func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	log.Printf("zenith listening on %s", s.addr)
	for {
		nc, err := ln.Accept()
		if err != nil {
			return err
		}
		conn := newConn(s.engine, nc)
		go conn.serve()
	}
}
