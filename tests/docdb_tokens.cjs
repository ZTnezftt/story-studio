// Optional local measurement. Requires tiktoken for Node.js, like agent_tokens.cjs.
// Run node tests/docdb_tokens.cjs [path-to-docdb] [encoding].
const { get_encoding } = require("tiktoken");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const assert = require("node:assert/strict");

const db = process.argv[2] || "bin/docdb";
const encoding = process.argv[3] || "o200k_base";
const tokenizer = get_encoding(encoding);
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "docdb-tokens-"));
const dir = path.join(tmp, "db");
const demo = path.join(tmp, "cabinet");
const env = { ...process.env };
delete env.DOCDB_SESSION;
const run = (root,...args) => execFileSync(db, ["-C", root, ...args], {encoding:"utf8", env});
const counts = s => ({bytes: Buffer.byteLength(s), tokens: tokenizer.encode(s).length});

try {
  fs.mkdirSync(dir);
  const docs = Array.from({length:100}, (_, i) => ({
    id: "r"+String(i+1).padStart(3,"0"),
    chapter: 4,
    title: "河流监测简报 "+(i+1),
    text: "第"+(i+1)+"处监测站在清晨采集水样，记录水温和流速。",
    pages: 5+i%12,
    state: i%3 ? "published" : "draft"
  }));
  fs.writeFileSync(path.join(dir,"docdb.json"),JSON.stringify({version:1,collections:{reports:{files:"reports.json",path:"$[*]"}}}));
  fs.writeFileSync(path.join(dir,"reports.json"),JSON.stringify(docs));
  run(demo,"demo");
  const find = {op:"find",collection:"reports",limit:100};
  const cases = {
    paragraphs:{...find,select:["chapter","text"]},
    table:{...find,select:["title","pages","state"]},
    search:{...find,search:"水样"},
    context:{op:"context",id:"r050",before:3,after:3,select:["text"]},
    group:{op:"aggregate",collection:"reports",groupBy:["state"],metrics:{n:{count:true},pages:{sum:"pages"}}},
    detail:{op:"get",id:"r050"},
    empty:{...find,where:{pages:{">":1000}}},
    describe:{op:"describe",collection:"reports"},
    legacy:{collection:"reports",fields:["title","pages","state"],limit:100},
    shot:{op:"get",id:"e4m16"},
    refs:{op:"refs",id:"p38",direction:"in",depth:2},
    basis:{op:"basis",from:"e4b16",to:"p38",kind:"adapted_from"}
  };
  const samples = {};
  for (const [name, req] of Object.entries(cases)) {
    const input = JSON.stringify(req);
    const root = ["shot","refs","basis"].includes(name) ? demo : dir;
    const json = run(root,"query",input);
    const archive = path.join(tmp, name+".json");
    const agent = run(root,"query",input,"--format","agent","--json-out",archive);
    assert.equal(json,fs.readFileSync(archive,"utf8"));
    const parsed = JSON.parse(json);
    const page = parsed.data ?? parsed;
    assert(!page.next, "sample must fit one page");
    if (["paragraphs","table","search","legacy"].includes(name)) {
      assert.equal(page.total,100);
      for (const d of docs) assert(agent.includes(d.id), "missing "+d.id);
    }
    if (name === "shot") {
      assert.equal(page.references.length,2);
      for (const link of page.references) {
        assert(link.basis && agent.includes(link.to));
        assert.equal(agent.split(link.basis).length,2);
      }
    }
    if (name === "refs") {
      assert.equal(page.total,3);
      for (const row of page.items) {
        assert(agent.includes(row.id));
        for (const link of row.via) assert(agent.includes(link.basis));
      }
    }
    if (name === "basis") assert(agent.includes(page.data.text));
    const a = counts(json), b = counts(agent);
    samples[name] = {json:a,agent:b,savedPercent:+(100*(1-b.tokens/a.tokens)).toFixed(1)};
  }
  console.log(JSON.stringify({encoding,samples},null,2));
} finally {
  tokenizer.free();
  fs.rmSync(tmp,{recursive:true,force:true});
}
