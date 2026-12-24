/**
 * Copies each column's heading onto its body cells as `data-label`, so a product's phone CSS can
 * stack every row and show the heading beside each value (SKF's phone layout). The first column is
 * the row's title and gets no label; a heading that is only screen-reader text (an actions column)
 * adds none, nor does a cell with `colspan`. It labels again whenever rows change and returns the
 * cleanup, so it works as a Svelte attachment.
 */
export function labelCells(table: HTMLTableElement): () => void {
	const label = () => {
		const heads = [...table.querySelectorAll("thead th")].map((th) =>
			th.querySelector(".sr-only")?.textContent?.trim() === th.textContent?.trim() ? "" : (th.textContent ?? "").trim()
		);
		for (const body of table.tBodies)
			for (const row of body.rows)
				[...row.cells].forEach((cell, i) => {
					if (i > 0 && heads[i] && !cell.hasAttribute("colspan") && cell.dataset.label !== heads[i])
						cell.dataset.label = heads[i];
				});
	};
	label();
	const observer = new MutationObserver(label);
	observer.observe(table, { childList: true, subtree: true, characterData: true });
	return () => observer.disconnect();
}
