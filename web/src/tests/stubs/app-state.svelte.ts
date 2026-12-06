// Vitest stand-in for SvelteKit's $app/state: a page whose url tests can set.
class Page {
	url = $state(new URL("http://localhost/skills"));
}
export const page = new Page();
