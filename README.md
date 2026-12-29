go run cmd/api/main.go http://localhost:3000 http://localhost:3001 http://localhost:3002
go run -race cmd/api/main.go http://localhost:3000 http://localhost:3001 http://localhost:3002

bun run index.ts --port 3000
bun run index.ts --port 3001
bun run index.ts --port 3002

# misbehaves on about half of its requests (slow, 500, hang, temporary outage)
bun run index.ts --port 3002 --chaos 0.5

# metrics
curl http://localhost:8080/metrics
