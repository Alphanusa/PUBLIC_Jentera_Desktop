/**
 * What the "Komputer ini" page says about a workspace. All its status texts are here, so they
 * can change without touching the screens.
 */
import type { IconName } from '#web/lib/ui/icons.ts';
import type { Tone } from '#web/lib/ui/tone.ts';
import type { Link, LocalSession, Profile, Workspace } from '../app.svelte.ts';

/** What the user is asked before something happens on this computer. */
export type Question =
	| { kind: 'allow' | 'describe' | 'forbid'; workspace: string }
	| { kind: 'stop' | 'quit'; workspace?: string }
	| { kind: 'end'; session: LocalSession };

export type Standing = {
	text: string;
	/** Only for something that the user should notice. */
	title?: string;
	tone?: 'warning' | 'danger';
	icon?: IconName;
	action?: 'login' | 'reconnect';
};

export function standing(workspace: Workspace, link: Link | undefined, running: number): Standing {
	const { name } = workspace;
	if (link?.status === 'removed') {
		return {
			title: `Akses dicabut dari ${name}`,
			text: `Sakelarnya mati sendiri. Nyalakan lagi kalau komputer ini masih mau dipakai di ${name}.`,
			tone: 'danger',
			icon: 'link_off'
		};
	}
	if (!link?.allowed) {
		return workspace.signed_in
			? { text: 'Tidak bisa membuka terminal atau file di komputer ini' }
			: { title: `Login ke ${name} sudah habis`, text: 'Login lagi untuk mengizinkan komputer ini.', tone: 'warning', icon: 'login', action: 'login' };
	}
	switch (link.status) {
		case 'connected':
			return { text: `Komputer ini tampil sebagai ${link.name}, ${running > 0 ? `${running} sesi berjalan` : 'belum ada sesi'}` };
		case 'replaced':
			return {
				title: `${name} tersambung ke komputer lain`,
				text: `${link.reason} Kalau komputer ini yang benar, sambungkan lagi.`,
				tone: 'warning',
				icon: 'warning',
				action: 'reconnect'
			};
		case 'disconnected':
			return {
				title: `${name} tidak bisa dihubungi`,
				text: 'Jentera mencoba menyambung lagi sendiri. Sesi di komputer ini tetap berjalan dan bisa kamu ambil alih.',
				tone: 'danger',
				icon: 'cloud_off',
				action: 'reconnect'
			};
		default:
			return { title: `Menyambung ke ${name}`, text: 'Biasanya hanya beberapa detik.', tone: 'warning', icon: 'hourglass_top' };
	}
}

/** Ways to administrator rights on this computer that no popup asks about. */
export type Risks = { admin: boolean; docker: boolean };

export function warnings(risks: Risks, system: string): { title: string; text: string }[] {
	const found = [];
	if (risks.admin) {
		found.push({
			title: system === 'windows' ? 'Popup persetujuan Windows sedang dimatikan' : 'Akunmu bisa sudo tanpa password',
			text: 'AI bisa mengubah apa saja di komputer ini tanpa popup persetujuan.'
		});
	}
	if (risks.docker) {
		found.push({ title: 'Akunmu bisa memakai Docker', text: 'Lewat Docker, AI bisa mengubah apa saja di komputer ini tanpa popup persetujuan.' });
	}
	return found;
}

export const programs = { codex: 'Codex', claude: 'Claude Code' };

/** What a profile is called, such as "Claude Code bawaan" and "Claude Code, Kantor". */
export const profileName = ({ provider, name, own }: Profile) => (own ? `${programs[provider]} bawaan` : `${programs[provider]}, ${name}`);

/** Who is signed in to a profile. */
export function signedIn({ provider, own, login }: Profile): { tone: Tone; icon: IconName; label: string } {
	switch (login?.status) {
		case undefined:
			return { tone: 'neutral', icon: 'hourglass_top', label: 'Login belum dicek' };
		case 'logged_in': {
			const who = [login.email && `sebagai ${login.email}`, login.plan && `paket ${login.plan}`].filter(Boolean).join(', ');
			return { tone: 'success', icon: 'check_circle', label: who ? `Login ${who}` : 'Sudah login' };
		}
		case 'cli_missing':
			return { tone: 'neutral', icon: 'download', label: `${programs[provider]} belum terpasang di komputer ini` };
		case 'unknown':
			return { tone: 'warning', icon: 'help', label: 'Login tidak bisa dicek' };
		default:
			return { tone: 'warning', icon: 'logout', label: own ? `Belum login. Jalankan ${provider} di terminal komputer ini` : 'Belum login' };
	}
}

/** Who has the control of a terminal. */
export function controller(session: LocalSession, workspace: string): string {
	if (session.local) return 'Dikendalikan kamu';
	return session.holder ? `Dikendalikan ${session.holder} dari ${workspace}` : `Dibuka dari ${workspace}`;
}

const clock = new Intl.DateTimeFormat('id-ID', { hour: '2-digit', minute: '2-digit' });
const day = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

export function since(time: string, now = new Date()): string {
	const at = new Date(time);
	return (at.toDateString() === now.toDateString() ? clock : day).format(at);
}

/** What a terminal is for and where it started, such as "Mencoba installer di C:\Projek". */
export function work({ purpose, directory }: LocalSession): string {
	if (!purpose) return directory;
	return directory ? `${purpose} di ${directory}` : purpose;
}
