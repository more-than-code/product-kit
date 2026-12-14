<script lang="ts" module>
	import { type VariantProps, tv } from "tailwind-variants";

	export const badgeVariants = tv({
		base: "h-5 gap-1 rounded-4xl border border-transparent px-2 py-0.5 text-xs font-medium transition-all has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&>svg]:size-3! group/badge inline-flex w-fit shrink-0 items-center justify-center overflow-hidden whitespace-nowrap focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 [&>svg]:pointer-events-none",
		variants: {
			variant: {
				default: "bg-primary text-primary-foreground [a]:hover:bg-primary/80",
				secondary: "bg-secondary text-secondary-foreground [a]:hover:bg-secondary/80",
				destructive: "bg-destructive/10 [a]:hover:bg-destructive/20 focus-visible:ring-destructive/20 dark:focus-visible:ring-destructive/40 text-[color:var(--destructive-tint-foreground,color-mix(in_oklch,var(--destructive),var(--foreground)_30%))] dark:bg-destructive/20",
				outline: "border-border text-foreground [a]:hover:bg-muted [a]:hover:text-muted-foreground",
				ghost: "hover:bg-muted hover:text-muted-foreground dark:hover:bg-muted/50",
				link: "text-primary underline-offset-4 hover:underline",
			},
		},
		defaultVariants: {
			variant: "default",
		},
	});

	export type BadgeVariant = VariantProps<typeof badgeVariants>["variant"];

	/**
	 * A status colour, the same names as `Notice` uses (`info`, `warning`, `success` and shadcn's
	 * `destructive` for `error`, from the product's `app.css`). With `variant="outline"` it tints
	 * the border and text; with any other variant it is a soft fill. Each product keeps its own map
	 * from status word to tone.
	 */
	export type BadgeTone = "neutral" | "info" | "success" | "warning" | "error";

	export const badgeToneClass: Record<BadgeTone, { fill: string; outline: string }> = {
		neutral: { fill: "bg-muted text-muted-foreground [a]:hover:bg-muted/80", outline: "border-border text-muted-foreground" },
		info: { fill: "bg-info/15 text-info [a]:hover:bg-info/25", outline: "border-info/50 text-info" },
		success: { fill: "bg-success/15 text-success [a]:hover:bg-success/25", outline: "border-success/50 text-success" },
		warning: { fill: "bg-warning/15 text-warning [a]:hover:bg-warning/25", outline: "border-warning/50 text-warning" },
		error: { fill: "bg-destructive/15 text-[color:var(--destructive-tint-foreground,color-mix(in_oklch,var(--destructive),var(--foreground)_30%))] [a]:hover:bg-destructive/25", outline: "border-destructive/50 text-destructive" },
	};
</script>

<script lang="ts">
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLAnchorAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		href,
		class: className,
		variant = "default",
		tone,
		children,
		...restProps
	}: WithElementRef<HTMLAnchorAttributes> & {
		variant?: BadgeVariant;
		/** A status colour over the variant; without it the badge is the variant alone. */
		tone?: BadgeTone;
	} = $props();
</script>

<svelte:element
	this={href ? "a" : "span"}
	bind:this={ref}
	data-slot="badge"
	{href}
	data-tone={tone}
	class={cn(badgeVariants({ variant }), tone && badgeToneClass[tone][variant === "outline" ? "outline" : "fill"], className)}
	{...restProps}
>
	{@render children?.()}
</svelte:element>
