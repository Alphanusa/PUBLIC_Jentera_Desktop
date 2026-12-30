/**
 * Moving and resizing a window without a system frame. The window hears these messages from
 * the page itself, because the press of the mouse must still be down when it takes over.
 */
type Host = { postMessage(message: string): void };
const host = (): Host | undefined => {
	const w = window as unknown as {
		chrome?: { webview?: Host };
		webkit?: { messageHandlers?: { external?: Host } };
	};
	return w.chrome?.webview ?? w.webkit?.messageHandlers?.external;
};

/** Attach to an element that moves the window. Its buttons keep working as buttons. */
export function moves(node: HTMLElement) {
	let pressed: { x: number; y: number } | undefined;
	const down = (event: MouseEvent) => {
		const free = !(event.target as Element).closest('button, a, input, [role=menu]');
		pressed = event.button === 0 && event.detail === 1 && free ? { x: event.screenX, y: event.screenY } : undefined;
	};
	const move = (event: MouseEvent) => {
		if (!pressed || !(event.buttons & 1)) return;
		if (Math.abs(event.screenX - pressed.x) + Math.abs(event.screenY - pressed.y) < 3) return;
		pressed = undefined;
		host()?.postMessage('wails:drag');
	};
	node.addEventListener('mousedown', down);
	node.addEventListener('mousemove', move);
	return () => {
		node.removeEventListener('mousedown', down);
		node.removeEventListener('mousemove', move);
	};
}

export type Edge = 'n' | 'e' | 's' | 'w' | 'ne' | 'nw' | 'se' | 'sw';
export function resize(edge: Edge) {
	host()?.postMessage(`wails:resize:${edge}-resize`);
}
