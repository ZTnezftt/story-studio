// Optional offline measurement of tests/agent_workflow.py --samples output.
// Requires tiktoken for Node.js. The Python acceptance suite has no npm dependency.
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { get_encoding } = require("tiktoken");

const samples = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
const encoding = process.argv[3] || "o200k_base";
const tokens = get_encoding(encoding);
const cache = new Map();
function count(text) {
  if (!cache.has(text)) cache.set(text, tokens.encode(text).length);
  return cache.get(text);
}
function series(key, perEpisode) {
  const rows = samples[key];
  assert.equal(rows.length, 60 * perEpisode, key);
  const values = Array(60).fill(0);
  rows.forEach((s, i) => { values[Math.floor(i / perEpisode)] += count(s); });
  return values;
}
function stats(values) {
  const total = values.reduce((a, b) => a + b, 0);
  return {total, mean: +(total / 60).toFixed(2), min: Math.min(...values), max: Math.max(...values)};
}
const add = (a, b) => a.map((n, i) => n + b[i]);
const context = series("context.before", 2);
const warm = series("context.after", 1);
const cold = series("context.cold", 1);
const draft = series("drafts.before", 3);
const review = series("drafts.after", 1);
const keys = series("drafts.keys", 1);
const textOnly = review.map((_, i) => {
  const ep = JSON.parse(samples["drafts.before"][i * 3 + 2]).data.episode;
  const blocks = ep.scenes.flatMap(s => s.blocks);
  assert.equal(ep.key, "e" + (i + 1));
  assert(samples["drafts.after"][i].includes(ep.title));
  for (const b of blocks) {
    assert(samples["drafts.after"][i].includes(b.text));
    assert(samples["drafts.keys"][i].includes(b.key));
  }
  // For scale only. Text alone omits scene and performance information.
  return count(blocks.map(b => b.text).join("\n"));
});
function compare(before, after) {
  const a = stats(before), b = stats(after);
  return {before: a, after: b, savedPercent: +((1 - b.total / a.total) * 100).toFixed(2)};
}
const report = {
  encoding, episodes: 60,
  context: compare(context, warm), saveAndRead: compare(draft, review),
  continuous: compare(add(context, draft), add(warm, review)),
  fresh: compare(add(context, draft), add(cold, review)),
  freshContext: stats(cold), readWithKeys: stats(keys), blockTextOnly: stats(textOnly),
};
tokens.free();
console.log(JSON.stringify(report, null, 2));
