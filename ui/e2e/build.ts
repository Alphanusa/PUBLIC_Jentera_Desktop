import { execFileSync } from 'node:child_process';

export const root = new URL('../..', import.meta.url).pathname;
export const program = `${root}dist/headless`;

export default function build() {
	execFileSync('go', ['build', '-tags', 'headless', '-o', program, '.'], { cwd: root, stdio: 'inherit' });
}
