package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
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

	var servers = []Server{}
	var healthyServers = []Server{}
	var counter = 0

	for _, arg := range args {
		target, err := url.Parse(arg)
		if err != nil {
			log.Fatal("Error parsing URL:", err)
		}
		servers = append(servers, Server{
			Address: arg,
			Health:  true,
			Proxy:   httputil.NewSingleHostReverseProxy(target),
		})
	}

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			for i := range servers {
				server := &servers[i]
				fmt.Printf("Checking health of %s\n", server.Address)
				resp, err := http.Get(server.Address + "/health")
				server.Health = true
				if err != nil {
					log.Printf("Health check failed for %s: %v", server.Address, err)
					server.Health = false
					continue
				}
				if resp.StatusCode != http.StatusOK {
					log.Printf("Health check failed for %s: status code %d", server.Address, resp.StatusCode)
					server.Health = false
					continue
				}
				resp.Body.Close()
			}
			healthyServers = []Server{}
			for _, server := range servers {
				if server.Health {
					healthyServers = append(healthyServers, server)
				}
			}
		}
	} ()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if len(healthyServers) == 0 {
			http.Error(w, "No healthy servers available", http.StatusServiceUnavailable)
			return
		}
		counter = counter % len(healthyServers)
		server := healthyServers[counter]
		counter = (counter + 1) % len(healthyServers)

		log.Printf("Forwarding %s %s to %s",
				r.Method,
				r.URL.Path,
				server.Address,
		)

		server.Proxy.ServeHTTP(w, r)
	})

	fmt.Println("Server running on :8080")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("Server error:", err)
	}
}

