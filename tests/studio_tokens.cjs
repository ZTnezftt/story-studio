// Optional local measurement. Run node tests/studio_tokens.cjs [studio] [encoding]
// with the tiktoken package available to Node.
const { get_encoding } = require("tiktoken");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const assert = require("node:assert/strict");

const studio = process.argv[2] || "bin/studio";
const encoding = process.argv[3] || "o200k_base";
const tokens = get_encoding(encoding);
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "studio-tokens-"));
const dir = path.join(tmp, "demo");
const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(STUDIO_|DOCDB_|GIT_)/.test(k)));
const run = (...args) => execFileSync(studio, [dir, ...args], {encoding: "utf8", env});

try {
  const { board, lastShot, lastAction } = JSON.parse(run("demo")).data;
  const { ifMatch } = JSON.parse(run("get", JSON.stringify({id: lastShot}))).data;
  const samples = {};
  const requests = {
    describe: {collection: "shots"},
    find: {collection: "shots", parent: board, select: ["key", "durationMs", "action"]},
    aggregate: {collection: "shots", metrics: {n: {count: true}, ms: {sum: "durationMs"}}},
    get: {id: lastShot},
    refs: {id: lastShot, direction: "out", depth: 2},
    basis: {from: lastShot, to: lastAction, kind: "source"},
    context: {id: lastShot, select: ["key", "visual"]},
    save: {preview: true, ops: [{op: "update", id: lastShot, ifMatch, set: {durationMs: 3500}}]}
  };
  for (const [op, req] of Object.entries(requests)) {
    const input = JSON.stringify(req);
    const json = run(op, input);
    const archive = path.join(tmp, op + ".json");
    const agent = run(op, input, "--format", "agent", "--json-out", archive);
    assert.equal(json, fs.readFileSync(archive, "utf8"));
    const { data } = JSON.parse(json);
    assert(!data.next && agent.startsWith("<" + op + " "));
    for (const row of data.items || []) if (row.id) assert(agent.includes(row.id));
    if (op === "save") assert(agent.includes("3000") && agent.includes("3500"));
    if (op === "get") assert(agent.includes(ifMatch));
    if (op === "basis") {
      assert(agent.includes(data.data.text) && agent.includes(data.reference.basis));
      assert.equal(agent.split(lastAction).length, 2);
    }
    const a = tokens.encode(json).length, b = tokens.encode(agent).length;
    samples[op] = {json: a, agent: b, savedPercent: +(100 * (1 - b / a)).toFixed(1)};
  }
  console.log(JSON.stringify({encoding, samples}, null, 2));
} finally {
  tokens.free();
  fs.rmSync(tmp, {recursive: true, force: true});
}
