package main

import (
	"fmt"
	"load-balancer/internal/metrics"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"
)

type Server struct {
	Address string
	Health bool
	Proxy  *httputil.ReverseProxy
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("Usage: go run main.go <target-server-url> <target-server-url> ...")
	}
	args := os.Args[1:]
	var mu sync.RWMutex

	var servers = []Server{}
	var healthyServers = []Server{}
	var counter = 0
	stats := metrics.New(args)

	for _, arg := range args {
		transport := &http.Transport{
			DialContext: (&net.Dialer{
					Timeout:   5 * time.Second,
					KeepAlive: 30 * time.Second,
			}).DialContext,

			ResponseHeaderTimeout: 3 * time.Second,

			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			MaxConnsPerHost:     50,

			IdleConnTimeout: 90 * time.Second,
		}
		target, err := url.Parse(arg)
		if err != nil {
			log.Fatal("Error parsing URL:", err)
		}
		servers = append(servers, Server{
			Address: arg,
			Health:  true,
			Proxy:   httputil.NewSingleHostReverseProxy(target),
		})
		servers[len(servers)-1].Proxy.Transport = transport
	}

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			for i := range servers {
				server := &servers[i]
				fmt.Printf("Checking health of %s\n", server.Address)

				client := http.Client{
					Timeout: 3 * time.Second,
				}

				resp, err := client.Get(server.Address + "/health")
				server.Health = true
				if err != nil {
					log.Printf("Health check failed for %s: %v", server.Address, err)
					server.Health = false
					continue
				}
				server.Health = resp.StatusCode == http.StatusOK
				resp.Body.Close()
			}
			newHealthyServers := []Server{}

			for _, server := range servers {
				stats.SetHealthy(server.Address, server.Health)
				if server.Health {
					newHealthyServers = append(newHealthyServers, server)
				}
			}

			mu.Lock()
			healthyServers = newHealthyServers
			mu.Unlock()
		}
	} ()

	nextServer := func() (Server, bool) {
		mu.Lock()
		defer mu.Unlock()

		if len(healthyServers) == 0 {
			return Server{}, false
		}
		server := healthyServers[counter%len(healthyServers)]
		counter++
		return server, true
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		server, ok := nextServer()
		if !ok {
			stats.NoHealthyServer()
			http.Error(w, "No healthy servers available", http.StatusServiceUnavailable)
			return
		}
		log.Printf("Forwarding %s %s to %s",
				r.Method,
				r.URL.Path,
				server.Address,
		)

		stats.Serve(server.Address, server.Proxy, w, r)
	})
	http.Handle("/metrics", stats)

	fmt.Println("Server running on :8080")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("Server error:", err)
	}
}

