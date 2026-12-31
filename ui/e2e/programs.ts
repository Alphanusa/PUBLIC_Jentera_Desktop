import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

/** Pretend Claude Code and Codex in a home folder. A login is the file "masuk" with an email. */
const claude = `#!/bin/sh
login=\${CLAUDE_CONFIG_DIR:-$HOME/.claude}/masuk
case "$1 $2" in
"--version ") echo "2.1.358 (Claude Code)" ;;
"auth status")
	if [ ! -f "$login" ]; then echo '{"loggedIn":false,"authMethod":"none"}'; exit 1; fi
	echo "{\\"loggedIn\\":true,\\"authMethod\\":\\"claude.ai\\",\\"email\\":\\"$(cat "$login")\\",\\"subscriptionType\\":\\"max\\"}" ;;
"auth login")
	echo "If the browser didn't open, visit:"
	echo "https://claude.ai/oauth/authorize?code=true&state=uji"
	printf 'Paste code here if prompted > '
	read -r code
	if [ "$code" = salah ]; then echo "Couldn't log in: That code wasn't accepted." >&2; exit 1; fi
	printf %s "$code" >"$login" ;;
"auth logout") rm "$login" ;;
*) cat >/dev/null ;;
esac
`;
/** Its login ends once the file "browser-selesai" is in the home folder. */
const codex = `#!/bin/sh
login=\${CODEX_HOME:-$HOME/.codex}/masuk
[ "$1" = --version ] && echo "codex-cli 0.180.0" && exit
while IFS= read -r line; do
	id=$(printf %s "$line" | sed -n 's/.*"id":\\([0-9]*\\).*/\\1/p')
	case $line in
	*'"account/read"'*)
		account=null
		[ -f "$login" ] && account="{\\"type\\":\\"chatgpt\\",\\"email\\":\\"$(cat "$login")\\",\\"planType\\":\\"plus\\"}"
		echo "{\\"id\\":$id,\\"result\\":{\\"account\\":$account}}" ;;
	*'"account/login/start"'*'"chatgpt"'*)
		echo "{\\"id\\":$id,\\"result\\":{\\"type\\":\\"chatgpt\\",\\"loginId\\":\\"1\\",\\"authUrl\\":\\"https://auth.openai.com/oauth/authorize?uji\\"}}"
		while [ ! -f "$HOME/browser-selesai" ]; do sleep 0.1; done
		printf codex@contoh.id >"$login"
		echo '{"method":"account/login/completed","params":{"loginId":"1","success":true,"error":null}}' ;;
	*'"account/logout"'*) rm -f "$login"; echo "{\\"id\\":$id,\\"result\\":{}}" ;;
	*'"model/list"'* | *'"hooks/list"'*) echo "{\\"id\\":$id,\\"result\\":{\\"data\\":[]}}" ;;
	*'"id"'*) echo "{\\"id\\":$id,\\"result\\":{}}" ;;
	esac
done
`;

/** Installs both in a home folder where somebody is signed in to Claude Code already. */
export function install(home: string, email: string) {
	const bin = join(home, '.local/bin');
	mkdirSync(bin, { recursive: true });
	mkdirSync(join(home, '.claude'));
	writeFileSync(join(home, '.claude/masuk'), email);
	// First, so the ones that this computer really has are not found.
	writeFileSync(join(home, '.profile'), 'PATH="$HOME/.local/bin:$PATH"\n');
	writeFileSync(join(bin, 'claude'), claude, { mode: 0o755 });
	writeFileSync(join(bin, 'codex'), codex, { mode: 0o755 });
}
