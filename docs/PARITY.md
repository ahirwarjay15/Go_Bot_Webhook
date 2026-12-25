# Feature inventory and verification matrix

| Original path or feature | Process dependency | Migration and evidence |
|---|---|---|
| cmd/bot | HTTP listener, health flags, retry and worker supervision, lease, getUpdates, getMe, command menu | HTTP function, explicit menu setup |
| Router | four update types, three handler groups, owner ordering, cached channel exclusion | shared handlers, per-actor claim |
| File and batch | typed collection in RAM, four-way copy, ten-minute timer | serialized state, ordered copy, expiry on access |
| Anime and links channel | channel map, debounce timer, local locks, goroutine, sleeps | persistent destination, synchronous panel, queued generation |
| Force Sub | membership fanout, animation loop, callback locks and pending requests | events and bounded animation |
| Settings and prompts | panel IDs, ephemeral prompts, frame lists and shortener input in RAM | typed session |
| Users | banned singleton and local cache, registration locks | authoritative reads |
| Deep links, Blink | delivery claim, 10 ms hold, item loop | checkpointed Bot API |
| Expiry and After Delete | watch, timer, startup recovery | durable tasks |
| Broadcast and pin | draft and job streams, 10 workers, recipient retries | chunk callbacks |
| Flood | process gate, polling lease | MongoDB deadline |
| Cleanup | 04:00 IST worker | signed daily schedule |
| Stats, export, bans, moderators | request and buffer lifetime | original handlers |
| Shortener and bot identity | bounded cache, process cache | scoped by API inputs and bot |
