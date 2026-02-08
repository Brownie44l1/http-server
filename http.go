package server

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"strconv"
)

var statusText = map[int]string{
	200: "OK",
	404: "Not Found",
	500: "Internal Server Error",
	400: "Bad Request",
}

type Request struct {
	Method  string
	Path    string
	Version string
	Header  map[string][]byte
	Body    []byte
}

func ParseRequest(reader *bufio.Reader, headers map[string][]byte) (*Request, error) {
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return nil, err
	}
	
	line = bytes.TrimRight(line, "\r\n")
	parts := bytes.SplitN(line, []byte(" "), 3)
	if len(parts) != 3 {
		return nil, errors.New("invalid request line")
	}
	
	req := &Request{
		Method:  string(parts[0]),
		Path:    string(parts[1]),
		Version: string(parts[2]),
		Header:  headers,
	}
	
	// Parse headers
	for {
		line, err := reader.ReadSlice('\n')
		if err != nil {
			return nil, err
		}
		
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			break
		}
		
		colon := bytes.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		
		key := bytes.ToLower(line[:colon])
		value := bytes.TrimSpace(line[colon+1:])
		headers[string(key)] = value
	}
	
	// Read body if present
	if contentLengthBytes, ok := headers["content-length"]; ok {
		contentLength, err := strconv.Atoi(string(contentLengthBytes))
		if err != nil || contentLength < 0 || contentLength > 10*1024*1024 {
			return nil, errors.New("invalid content-length")
		}
		
		if contentLength > 0 {
			req.Body = make([]byte, contentLength)
			_, err = io.ReadFull(reader, req.Body)
			if err != nil {
				return nil, err
			}
		}
	}
	
	return req, nil
}

func WriteResponse(conn net.Conn, buf *bytes.Buffer, statusCode int, body []byte, closeConn bool) error {
	buf.Reset()
	
	buf.WriteString("HTTP/1.1 ")
	buf.WriteString(strconv.Itoa(statusCode))
	buf.WriteByte(' ')
	buf.WriteString(statusText[statusCode])
	buf.WriteString("\r\n")
	
	if closeConn {
		buf.WriteString("Connection: close\r\n")
	} else {
		buf.WriteString("Connection: keep-alive\r\n")
		buf.WriteString("Keep-Alive: timeout=60, max=10000\r\n")
	}
	
	buf.WriteString("Content-Length: ")
	buf.WriteString(strconv.Itoa(len(body)))
	buf.WriteString("\r\n\r\n")
	buf.Write(body)
	
	_, err := buf.WriteTo(conn)
	return err
}