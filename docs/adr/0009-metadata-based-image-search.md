# Metadata-based image search

We needed to provide image search capability across crawled websites without downloading and hosting heavy binary image assets. We decided to index images as independent documents in Bluge with rich metadata (alt text, title, figcaption context, dimensions, and parent page title), exposed via `GET /api/search?type=image` and rendered through a tabbed photo grid interface in Astro using `referrerpolicy="no-referrer"`.
