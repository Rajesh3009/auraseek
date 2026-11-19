# Unified single binary build pipeline

We wanted a frictionless developer and deployment workflow that yields a single self-contained binary containing both backend server and Astro frontend. We decided to create unified build automation (`build.ps1` and `Makefile`) that compiles the Astro project via `npm run build` into `ui/dist` and subsequently compiles the Go server embedding `ui/dist` via `//go:embed`.
