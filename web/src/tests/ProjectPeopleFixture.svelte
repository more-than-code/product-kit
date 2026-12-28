<script lang="ts">
	import { ProjectPeople, type Person, type ProjectPerson } from "../lib/components/project-people/index.js";

	// A product's page: it holds the answer of its API and changes it after a call.
	let { start, turns = false, ...rest }: { start: ProjectPerson[]; turns?: boolean; [prop: string]: unknown } = $props();
	// svelte-ignore state_referenced_locally
	let people = $state(start);
	let turned = $state(false);
	const account = $derived(turns && !turned ? { name: "ann", onconvert: async () => void (turned = true) } : null);
</script>

<ProjectPeople
	project="web"
	org={turned ? "acme-new" : "acme"}
	visibility="private"
	manages
	{people}
	{account}
	onadd={async (person: Person, role) => void people.push({ ...person, role, source: "project", own: role })}
	onrole={async (person, role) => void (people = people.map((p) => (p.id === person.id ? { ...p, role, own: role } : p)))}
	onremove={async (person) => void (people = people.filter((p) => p.id !== person.id))}
	{...rest}
/>
