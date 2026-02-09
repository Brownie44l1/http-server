# High-Performance HTTP/1.1 Server in Go

A zero-allocation HTTP server achieving **60,000+ requests/sec** on modest hardware through careful optimization.

## Performance

```bash
$ wrk -t12 -c100 -d60s http://localhost:8080/
Running 1m test @ http://localhost:8080/
  12 threads and 100 connections
  Thread Stats   Avg      Stdev     Max   +/- Stdev
    Latency     1.76ms    1.64ms  21.08ms   78.71%
    Req/Sec    15.10k     1.63k   20.20k    70.42%
  3,333,561 requests in 1.00m, 352.88MB read
Requests/sec:  57,473.17
Transfer/sec:      5.87MB
```

**Hardware:** HP ProBook x360 11 G1 EE (Intel Pentium N4200, 4 cores)

## Key Optimizations

### 1. Per-Connection Buffers
```go
reader := bufio.NewReaderSize(conn, 8192)
responseBuf := bytes.NewBuffer(make([]byte, 0, 4096))
headers := make(map[string][]byte, 16)

for requestCount := 0; requestCount < 10000; requestCount++ {
    // Reuse same buffers - zero allocations after warmup
}
```

**Impact:** Eliminated sync.Pool lock contention (3x throughput improvement)

### 2. Zero-Copy Headers
```go
Header: map[string][]byte  // Slices point into read buffer
```

**Impact:** No string allocations during parsing

### 3. Long-Lived Connections
```go
const maxRequests = 10000  // Handle 10k requests per connection
```

**Impact:** Amortizes allocation cost, reduces TCP handshake overhead

## Architecture

```
Client → [Accept Loop] → [handleConnection goroutine]
                              ↓
                         [8KB buffer reused 10k times]
                              ↓
                         [Parse → Route → Respond]
```

- **One goroutine per connection** (leverages Go's netpoller)
- **Per-connection buffers** (no pooling, no locks)
- **Inline parsing** (no intermediate allocations)

## Usage

```bash
go run cmd/main.go
```

Server starts on `:8080` with pprof on `:6060`

## Benchmark

```bash
# Progressive load test
wrk -t4 -c100 -d30s http://localhost:8080/
wrk -t8 -c1000 -d30s http://localhost:8080/
wrk -t12 -c5000 -d30s http://localhost:8080/
```

## Evolution

| Optimization | Req/sec | Improvement |
|--------------|---------|-------------|
| Initial (with defer bug) | 19k | baseline |
| Fixed defer + maxRequests | 25k | +32% |
| Removed sync.Pool | 60k | +216% |

## Design Trade-offs

**Memory for Speed:**
- 13 KB per connection (vs pooling)
- Acceptable: 10k connections = 130 MB

**Long Connections:**
- Optimized for 1k-10k requests per connection
- Not ideal for short-lived connections (1-10 requests)

**Simplicity:**
- No middleware, no router
- Pure speed over features

### https://belmont-blog.vercel.app/projects/http-server.html

## License

MIT