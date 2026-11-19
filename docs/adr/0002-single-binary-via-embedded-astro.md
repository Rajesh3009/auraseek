# Single binary delivery via embedded static Astro MPA

We wanted an MPA frontend using Astro while distributing the entire backend and UI as a single self-contained executable. We decided to build Astro using `output: 'static'` into a `dist/` directory and bundle the static artifacts into the Go binary at compile time via Go's `//go:embed`, allowing Go's HTTP server to serve both the search UI and the JSON API without requiring Node.js in production.
