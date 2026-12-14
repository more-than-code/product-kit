import ConsentCard from "./consent-card.svelte";
import ConsentScopes, { type ConsentScope } from "./consent-scopes.svelte";
import ConsentUnavailable from "./consent-unavailable.svelte";
import { consentRedirect } from "./redirect.js";

export { ConsentCard, ConsentScopes, ConsentUnavailable, consentRedirect, type ConsentScope };
