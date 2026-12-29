const args = Bun.argv;

function numberArg(name: string, fallback: number) {
  const index = args.indexOf(name);
  if (index === -1) return fallback;
  const value = Number(args[index + 1]);
  if (Number.isNaN(value)) throw new Error(`${name} needs a number`);
  return value;
}

const port = numberArg("--port", 3000);
// Chance (0 to 1) that a request misbehaves.
const chaos = numberArg("--chaos", 0);

const OUTAGE_MS = 15_000;
let downUntil = 0;

async function misbehave() {
  const roll = Math.random();

  if (roll < 0.4) {
    console.log("chaos: slow response (1s)");
    await Bun.sleep(1_000);
    return new Response(`Slow hello from Bun! ${port}`);
  }
  if (roll < 0.7) {
    console.log("chaos: 500 error");
    return new Response(`Random failure on ${port}`, { status: 500 });
  }
  if (roll < 0.9) {
    // Longer than the load balancer's 3s ResponseHeaderTimeout.
    console.log("chaos: hanging (5s)");
    await Bun.sleep(5_000);
    return new Response(`Too late from ${port}`);
  }
  console.log(`chaos: outage, unhealthy for ${OUTAGE_MS / 1000}s`);
  downUntil = Date.now() + OUTAGE_MS;
  return new Response(`${port} is down`, { status: 503 });
}

Bun.serve({
  port,

  fetch(req) {
    const url = new URL(req.url);
    const down = Date.now() < downUntil;

    if (url.pathname === "/health") {
      return down
        ? new Response("DOWN", { status: 503 })
        : new Response("OK");
    }
    if (down) {
      return new Response(`${port} is down`, { status: 503 });
    }
    if (Math.random() < chaos) {
      return misbehave();
    }
    return new Response("Hello from Bun! " + port);
  },
});

console.log(`Server running at http://localhost:${port} (chaos: ${chaos})`);
