// Waits until the user is done in the browser, then shows the next page.
const errand = document.body.dataset.wait;

async function wait() {
	for (;;) {
		try {
			const answer = await fetch(`/_desktop/wait?for=${errand}`);
			const { next } = await answer.json();
			if (next) return location.replace(next);
		} catch {
			await new Promise((resolve) => setTimeout(resolve, 1000));
		}
	}
}
if (errand) void wait();
