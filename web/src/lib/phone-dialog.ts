/**
 * Deploybot's phone rule for dialogs (its `app.css`), as classes: below 640 px the dialog is a sheet
 * at the bottom of the screen, above the on-screen keyboard. `!` beats an alert dialog's
 * `data-[size=default]:max-w-xs`. Used by `Confirm` and `FormDialog`.
 */
export const PHONE_DIALOG =
	"max-sm:top-auto max-sm:bottom-[var(--keyboard-inset,0px)] max-sm:left-0 max-sm:translate-x-0 max-sm:translate-y-0 max-sm:w-full max-sm:max-w-none! max-sm:max-h-[min(85dvh,calc(100dvh-var(--keyboard-inset,0px)-1rem))] max-sm:rounded-b-none max-sm:rounded-t-2xl max-sm:pb-[max(1rem,env(safe-area-inset-bottom))]";
