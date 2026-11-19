# Bluge for embedded search index

We needed an embedded full-text search engine library in Go with modern scoring and no external server dependencies. We chose Bluge over Bleve because it provides native BM25 scoring, lower memory footprint via memory-mapped segments, and is pure Go with zero CGO dependencies.
