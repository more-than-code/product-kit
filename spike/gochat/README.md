# Go chat spike (never merged)

Throwaway spike for DD item b1xm: can a whole Go HTTP server on Vercel (framework preset `go`,
`main.go` listening on `$PORT`) serve a streamed chat turn? Toy code only; no product prompts,
tools or keys in this branch.

Step 0 (platform check): `GET /stream?seconds=N&ms=250&id=label` sends one SSE event every
`ms` milliseconds for `N` seconds and logs start, progress every 30 s, and how it ended
(`done`, `cancelled` when the client went away, or `write failed`).

Run locally: `go run .` then `curl -N 'localhost:8080/stream?seconds=5'`.
