/**
 * Starts the installed program for MCP on a real Windows, as an AI app does (see
 * build/windows/try.ps1): node stdio.mjs <Jentera.exe> <folder where the fake repeats> <folder without an app>
 */
import assert from 'node:assert';
import { spawnSync } from 'node:child_process';

const [program, open, closed] = process.argv.slice(2);
const message = `${JSON.stringify({ jsonrpc: '2.0', id: 7, method: 'initialize', params: { text: 'é'.repeat(50_000) } })}\n`;
const run = (dir) => spawnSync(program, ['mcp'], { input: message, encoding: 'utf8', timeout: 20_000, env: { ...process.env, JENTERA_DATA: dir } });

const answered = run(open);
assert.deepEqual([answered.status, answered.stdout === message], [0, true], `${answered.error} ${answered.stderr}`);
const refused = run(closed);
assert.equal(refused.status, 1);
assert.match(JSON.parse(refused.stdout).error.message, /tidak terbuka/);
console.log(`stdio lewat ${program} jalan:`, refused.stdout.trim());
