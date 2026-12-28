const args = Bun.argv;

const portIndex = args.indexOf("--port");
const port = portIndex !== -1
  ? Number(args[portIndex + 1])
  : 3000;

Bun.serve({
  port,

  fetch(req) {
    return new Response("Hello from Bun! " + port);
  },
});

console.log(`Server running at http://localhost:${port}`);