const args = Bun.argv;

const portIndex = args.indexOf("--port");
const port = portIndex !== -1
  ? Number(args[portIndex + 1])
  : 3000;

Bun.serve({
  port,

  fetch(req) {
    const url = new URL(req.url);

    if (url.pathname === "/health") {
      return new Response("OK");
    }
    return new Response("Hello from Bun! " + port);
  },
});

console.log(`Server running at http://localhost:${port}`);