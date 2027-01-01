// Connects the screens of one workspace to the app around them. It only talks with the app's
// own bar, whose origin the gateway puts above this line.
addEventListener('message', (event) => {
	if (event.origin !== shell) return;
	const { type, value } = event.data ?? {};
	if (type === 'theme') apply(value);
	if (type === 'open') open(value);
});

// The app's workspace picker lies over the foot of the menu. It goes behind dialogs, which it
// can not see by itself.
document.documentElement.style.setProperty('--menu-foot', '56px');
let dialogs = 0;
const { showModal } = HTMLDialogElement.prototype;
HTMLDialogElement.prototype.showModal = function () {
	showModal.call(this);
	count(1);
	this.addEventListener('close', () => count(-1), { once: true });
};
function count(change) {
	dialogs += change;
	parent.postMessage({ type: 'dialog', value: dialogs > 0 }, shell);
}

let told = document.documentElement.dataset.theme ?? 'system';

function apply(mode) {
	told = mode;
	if (mode === 'system') delete document.documentElement.dataset.theme;
	else document.documentElement.dataset.theme = mode;
	const key = 'jentera:mode';
	const oldValue = localStorage.getItem(key);
	const newValue = mode === 'system' ? null : mode;
	if (newValue === null) localStorage.removeItem(key);
	else localStorage.setItem(key, newValue);
	// The web app shows the choice in its menu; browsers send this only to other tabs.
	dispatchEvent(new StorageEvent('storage', { key, oldValue, newValue, storageArea: localStorage }));
}

new MutationObserver(() => {
	const mode = document.documentElement.dataset.theme ?? 'system';
	if (mode === told) return;
	told = mode;
	void fetch('/_desktop/theme', { method: 'POST', body: mode });
}).observe(document.documentElement, { attributeFilter: ['data-theme'] });

// Other sites open in the browser of this computer, where the user is signed in to them.
addEventListener('click', (event) => {
	const link = event.target instanceof Element && event.target.closest('a[target=_blank]');
	if (!link || event.defaultPrevented) return;
	event.preventDefault();
	void fetch('/_desktop/open', { method: 'POST', body: link.href });
});

/** The web app's router follows clicks on links, which keeps open terminals open. */
function open(path) {
	const link = document.createElement('a');
	link.href = path;
	link.hidden = true;
	document.body.append(link);
	link.click();
	link.remove();
}
