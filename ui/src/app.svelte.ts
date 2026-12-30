/** What the app around the workspaces sends. The Go type is `State` in shell/http.go. */
export type Workspace = {
	id: string;
	name: string;
	color: string;
	host: string;
	origin: string;
	signed_in: boolean;
	signing_in: boolean;
	login_error: string;
	connected: boolean;
	problem: string;
	pending: number;
};
export type State = {
	workspaces: Workspace[];
	adding: Workspace | null;
	active: string;
	theme: 'system' | 'light' | 'dark';
	maximised: boolean;
	system: string;
	version: string;
	settings: { notifications: boolean; autostart: boolean };
};
export type Order = { workspace: string; path: string };

let current = $state.raw<State>();
export const app = {
	get state() {
		return current;
	}
};

export function listen(onorder: (order: Order) => void): () => void {
	// Reconnects by itself, and gets the whole state again.
	const events = new EventSource('/api/events');
	events.addEventListener('state', (event: MessageEvent<string>) => {
		current = JSON.parse(event.data);
		const { theme } = current!;
		if (theme === 'system') delete document.documentElement.dataset.theme;
		else document.documentElement.dataset.theme = theme;
	});
	events.addEventListener('open', (event: MessageEvent<string>) => onorder(JSON.parse(event.data)));
	return () => events.close();
}

/** Does something in the app. Throws an Error with a sentence for the user. */
export async function send(method: string, path: string, body?: unknown): Promise<void> {
	let answer: Response;
	try {
		answer = await fetch(`/api/${path}`, { method, body: JSON.stringify(body ?? {}) });
	} catch {
		throw new Error('Aplikasi tidak menjawab. Tutup lalu buka lagi.');
	}
	if (answer.ok) return;
	const { message } = await answer.json().catch(() => ({}));
	throw new Error(message ?? 'Terjadi kesalahan di aplikasi.');
}

export const messageOf = (error: unknown) => (error instanceof Error ? error.message : String(error));

/** The codes of Jentera's login, which the web app shows on its own login page too. */
const loginErrors: Record<string, string> = {
	no_access: 'Akunmu belum diberi akses. Minta admin memberi izin Jentera, lalu coba lagi.',
	login_expired: 'Waktu login habis. Coba lagi.',
	login_cancelled: 'Login dibatalkan.',
	provider_unavailable: 'Penyedia login tidak bisa dihubungi. Tunggu sebentar, lalu coba lagi.'
};
export const loginError = (code: string) =>
	loginErrors[code] ?? (/^[a-z_]*$/.test(code) ? 'Login gagal. Coba lagi. Kalau tetap gagal, hubungi admin.' : code);
