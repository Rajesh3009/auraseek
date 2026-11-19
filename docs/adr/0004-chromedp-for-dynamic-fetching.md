# Chromedp for headless browser automation

We needed a headless browser solution in Go to execute JavaScript on dynamic single-page applications without depending on external Node.js or Selenium servers. We chose `chromedp` because it communicates directly with Chrome DevTools Protocol (CDP) via WebSockets in pure Go and automatically leverages locally installed Chromium/Chrome or Microsoft Edge.
