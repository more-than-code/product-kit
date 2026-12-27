<script lang="ts">
	import DocsNav from "../lib/DocsNav.svelte";

	// One route for several docs pages: the same DocsNav, then other sections.
	let id = $state("one");
</script>

<button class="other" onclick={() => (id = "two")}>Next page</button>
<DocsNav sections={[{ id, label: id }]}><h2 {id}>{id}</h2></DocsNav>
