# Persistent crawl queue and state in bbolt

We needed crawl operations to survive process interruptions and avoid duplicate fetching without deploying an external database or message broker. We decided to store the URL queue, visited set, and job status in an embedded `bbolt` database alongside the Bluge index, enabling crash recovery, pause/resume capability, and zero external infrastructure.
