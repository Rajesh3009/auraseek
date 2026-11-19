# Readability-based content extraction pipeline

We needed to prevent non-content elements (menus, navigation bars, footers, scripts, and cookie banners) from polluting the search index and corrupting BM25 relevance scores. We decided to place a readability-based DOM extraction pipeline before the indexer to isolate clean article/document text, title, and metadata.
