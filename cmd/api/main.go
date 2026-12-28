package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("Usage: go run main.go <target-server-url> <target-server-url> ...")
	}
	args := os.Args[1:]

	var ports = []*httputil.ReverseProxy{}
	var counter = 0

	for _, arg := range args {
		target, err := url.Parse(arg)
		if err != nil {
			log.Fatal("Error parsing URL:", err)
		}
		ports = append(ports, httputil.NewSingleHostReverseProxy(target))
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("Forwarding %s %s to %s", r.Method, r.URL.Path, args[counter])
		counter = (counter + 1) % len(ports)
		ports[counter].ServeHTTP(w, r)
	})

	fmt.Println("Server running on :8080")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("Server error:", err)
	}
}

