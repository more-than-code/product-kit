<script lang="ts">
	import * as Dialog from "../lib/components/dialog/index.js";
	import * as InputGroup from "../lib/components/input-group/index.js";
	import * as RadioGroup from "../lib/components/radio-group/index.js";
	import * as Collapsible from "../lib/components/collapsible/index.js";

	let {
		dialogOpen = $bindable(false),
		showCloseButton = true,
		choice = $bindable("a"),
		expanded = $bindable(false),
		note = $bindable(""),
	}: {
		dialogOpen?: boolean;
		showCloseButton?: boolean;
		choice?: string;
		expanded?: boolean;
		note?: string;
	} = $props();
</script>

<Dialog.Root bind:open={dialogOpen}>
	<Dialog.Content {showCloseButton}>
		<Dialog.Header>
			<Dialog.Title>Rename report</Dialog.Title>
			<Dialog.Description>Give it a name you will find later.</Dialog.Description>
		</Dialog.Header>
		<Dialog.Footer showCloseButton />
	</Dialog.Content>
</Dialog.Root>

<InputGroup.Root>
	<InputGroup.Addon data-testid="addon"><InputGroup.Text>@</InputGroup.Text></InputGroup.Addon>
	<InputGroup.Input placeholder="handle" />
	<InputGroup.Addon align="inline-end"><InputGroup.Button>Go</InputGroup.Button></InputGroup.Addon>
</InputGroup.Root>

<InputGroup.Root data-testid="search-group">
	<InputGroup.Input placeholder="search" />
	<InputGroup.Addon align="inline-end"><InputGroup.Button size="icon-xs" aria-label="Clear">x</InputGroup.Button></InputGroup.Addon>
</InputGroup.Root>

<InputGroup.Root>
	<InputGroup.Textarea bind:value={note} placeholder="note" />
</InputGroup.Root>

<RadioGroup.Root bind:value={choice}>
	<RadioGroup.Item value="a" aria-label="A" />
	<RadioGroup.Item value="b" aria-label="B" />
</RadioGroup.Root>

<Collapsible.Root bind:open={expanded}>
	<Collapsible.Trigger>More</Collapsible.Trigger>
	<Collapsible.Content>Hidden detail</Collapsible.Content>
</Collapsible.Root>
