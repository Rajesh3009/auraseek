# Hybrid crawler strategy with static HTTP and headless browser fallback

Web pages vary between traditional server-rendered HTML and client-rendered JavaScript SPAs. We decided to implement a hybrid fetching strategy where a fast, lightweight HTTP client serves as the default Static Fetcher, while a Chrome DevTools Protocol (CDP) headless browser serves as a Dynamic Fetcher for sites requiring JavaScript execution or when static fetching yields insufficient body content.
