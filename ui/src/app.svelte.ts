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
	/** Who is signed in. Empty until the server said so. */
	user: string;
	/** How many files of its servers are open in an editor on this computer. */
	editing: number;
};
/** A workspace that knows this computer. */
export type Link = {
	workspace: string;
	/** What the workspace calls this computer. */
	name: string;
	allowed: boolean;
	status: 'off' | 'connecting' | 'connected' | 'disconnected' | 'replaced' | 'removed';
	reason: string;
	/** Whether it follows the profiles here. An older Jentera uses the logins that were here already. */
	profiles: boolean;
};
/** A terminal that a workspace opened on this computer. */
export type LocalSession = {
	id: string;
	workspace: string;
	name: string;
	purpose: string;
	directory: string;
	running: boolean;
	/** Whether the person at this computer has the control. */
	local: boolean;
	/** Who has the control in the workspace, if anyone. */
	holder: string;
	started_at: string;
	cols: number;
	rows: number;
};
/** A login of Codex or Claude Code on this computer. */
export type Profile = {
	id: string;
	provider: 'codex' | 'claude';
	name: string;
	/** The login that was here without Jentera, which never changes it. */
	own: boolean;
	note: string;
	ask_first: boolean;
	/** The workspaces that may use it. */
	workspaces: string[];
	/** Null before the program was asked. */
	login: { installed: boolean; status: 'logged_in' | 'logged_out' | 'cli_missing' | 'unknown'; email: string; plan: string } | null;
};
export type Computer = {
	name: string;
	problem: string;
	links: Link[];
	sessions: LocalSession[];
	/** Where AI puts its work here, for every workspace. */
	project_folder: string;
	in_onedrive: boolean;
	/** In the order in which AI prefers them. */
	profiles: Profile[];
	checking: boolean;
	/** The login that waits for the user, or that failed. The link is empty until the program gave it. */
	signing_in: { profile: string; link: string; error: string } | null;
};
export type Settings = { notifications: boolean; agent_done: boolean; autostart: boolean; keep_running: boolean; /** The path of a program, or empty for the first of `editors`. */ editor: string };
export type State = {
	workspaces: Workspace[];
	adding: Workspace | null;
	/** Null where this computer can not be controlled. */
	computer: Computer | null;
	/** The id of a workspace, 'computer', or 'settings'. */
	active: string;
	theme: 'system' | 'light' | 'dark';
	maximised: boolean;
	system: string;
	version: string;
	settings: Settings;
	/** Text editors that were found on this computer, the best first. */
	editors: { name: string; path: string }[];
};
/** Shows a page of a workspace, or asks something. The tray sends these. */
export type Order = { workspace: string; path: string; dialog: '' | 'allow' | 'forbid' | 'stop' | 'quit' };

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
	events.addEventListener('order', (event: MessageEvent<string>) => onorder(JSON.parse(event.data)));
	return () => events.close();
}

/** Why the app did not do something, with a sentence for the user as its message. */
export class Failure extends Error {
	readonly code: string;
	readonly replaceable: boolean;
	constructor(answer: { error?: string; message?: string; replaceable?: boolean }) {
		super(answer.message ?? 'Terjadi kesalahan di aplikasi.');
		this.code = answer.error ?? '';
		this.replaceable = !!answer.replaceable;
	}
}

/** Does something in the app, and returns its answer. Throws a Failure. */
export async function send<T = void>(method: string, path: string, body?: unknown): Promise<T> {
	let answer: Response;
	try {
		answer = await fetch(`/api/${path}`, { method, body: method === 'GET' ? undefined : JSON.stringify(body ?? {}) });
	} catch {
		throw new Failure({ message: 'Aplikasi tidak menjawab. Tutup lalu buka lagi.' });
	}
	const data = await answer.json().catch(() => ({}));
	if (!answer.ok) throw new Failure(data);
	return data;
}

export const messageOf = (error: unknown) => (error instanceof Error ? error.message : String(error));

/** Why an address can not become a workspace, by the code of the Failure. */
export const addressErrors: Record<string, { title: string; text: string }> = {
	unreachable: {
		title: 'Alamat tidak bisa dihubungi',
		text: 'Cek ejaan alamat dan internetmu. Jentera kantor kadang hanya bisa dibuka lewat VPN.'
	},
	not_jentera: { title: 'Alamat ini bukan Jentera', text: 'Ada jawaban, tetapi bukan dari Jentera. Minta alamat yang benar ke admin.' },
	app_old: { title: 'Aplikasi perlu diperbarui', text: 'Jentera itu memakai versi yang lebih baru dari aplikasi ini.' },
	server_old: { title: 'Jentera itu versi lama', text: 'Minta admin memperbaruinya, lalu coba lagi.' }
};

/** The codes of Jentera's login, which the web app shows on its own login page too. */
const loginErrors: Record<string, string> = {
	no_access: 'Login berhasil, tetapi akunmu belum boleh masuk ke Jentera ini. Minta akses ke admin.',
	login_expired: 'Waktu login habis. Coba lagi.',
	login_cancelled: 'Login dibatalkan.',
	provider_unavailable: 'Penyedia login tidak bisa dihubungi. Tunggu sebentar, lalu coba lagi.'
};
export const loginError = (code: string) =>
	loginErrors[code] ?? (/^[a-z_]*$/.test(code) ? 'Login gagal. Coba lagi. Kalau tetap gagal, hubungi admin.' : code);
