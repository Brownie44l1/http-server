package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	_ "net/http/pprof"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"server"
)

var (
	helloBody    = []byte("Hello, World!")
	notFoundBody = []byte("Not Found")
	
	activeConnections int64
	totalRequests     int64
)

func main() {
	runtime.GOMAXPROCS(runtime.NumCPU())
	
	go func() {
		log.Println("pprof server: http://localhost:6060/debug/pprof")
		log.Fatal(http.ListenAndServe("localhost:6060", nil))
	}()
	
	go statsLogger()

	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var opErr error
			err := c.Control(func(fd uintptr) {
				opErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			})
			if err != nil {
				return err
			}
			return opErr
		},
	}

	listener, err := lc.Listen(context.Background(), "tcp", ":8080")
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()

	log.Printf("Server listening on :8080")

	for i := 0; i < runtime.NumCPU(); i++ {
		go acceptLoop(listener)
	}

	select {}
}

func statsLogger() {
	ticker := time.NewTicker(5 * time.Second)
	lastRequests := int64(0)
	
	for range ticker.C {
		current := atomic.LoadInt64(&totalRequests)
		rps := (current - lastRequests) / 5
		lastRequests = current
		
		log.Printf("active=%d total=%d rps=%d goroutines=%d",
			atomic.LoadInt64(&activeConnections),
			current,
			rps,
			runtime.NumGoroutine(),
		)
	}
}

func acceptLoop(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}

		if tcpConn, ok := conn.(*net.TCPConn); ok {
			tcpConn.SetNoDelay(true)
			tcpConn.SetKeepAlive(true)
			tcpConn.SetKeepAlivePeriod(3 * time.Minute)
		}

		atomic.AddInt64(&activeConnections, 1)
		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer func() {
		atomic.AddInt64(&activeConnections, -1)
		conn.Close()
	}()
	
	const (
		maxRequests   = 10000
		idleTimeout   = 60 * time.Second
		writeTimeout  = 10 * time.Second
		bufferSize    = 8192
	)
	
	reader := bufio.NewReaderSize(conn, bufferSize)
	responseBuf := bytes.NewBuffer(make([]byte, 0, 4096))
	headers := make(map[string][]byte, 16)
	
	for requestCount := 0; requestCount < maxRequests; requestCount++ {
		conn.SetReadDeadline(time.Now().Add(idleTimeout))
		
		req, err := server.ParseRequest(reader, headers)
		if err != nil {
			if err != io.EOF && requestCount == 0 {
				server.WriteResponse(conn, responseBuf, 400, []byte("Bad Request"), true)
			}
			return
		}
		
		atomic.AddInt64(&totalRequests, 1)
		
		statusCode, body := route(req)
		closeConn := bytes.Equal(headers["connection"], []byte("close"))
		
		conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if err := server.WriteResponse(conn, responseBuf, statusCode, body, closeConn); err != nil {
			return
		}
		
		if closeConn {
			return
		}
		
		for k := range headers {
			delete(headers, k)
		}
	}
}

func route(req *server.Request) (int, []byte) {
	switch req.Path {
	case "/":
		return 200, helloBody
	case "/echo":
		return 200, req.Body
	default:
		return 404, notFoundBody
	}
}