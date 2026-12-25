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

## Commands and evidence

The original command definitions live in [bot_commands.go](../internal/services/bot_commands.go). See [dispatch order](../internal/webhook/router.go) and [baseline source inventory](BASELINE.md).

| Area | Names and checks |
|---|---|
| Public menu | /start including the legacy payload. TestDeeplinkTokenFormat, TestLocalPublicStart and TestBatchExpiryDeployment |
| Owner menu | /settings /file /anime /batch /shortener /stats /broadcast /ban /unban /cancel /add_mod /del_mod /pin_broadcast. TestAdminCommandsRejectNonOwnerBeforeIO, TestOwnerPanelFormatting, TestBroadcastResumePinCancel |
| Settings menu | /set_start /set_start_text /set_invalid /set_invalid_text /set_auto_delete /set_auto_delete_time /set_notice /set_after_delete /set_after_delete_text /set_after_delete_button /set_shortener. TestConcurrentUpdatesAndSession exercises a no-argument timer prompt and explicit enable. TestToggleCheckpoint covers replay of a setting write |
| Hidden owner controls | /link_channel /export /export_files. TestCanonicalOwnerCommands and TestLinksPicker |
| Additional routes | /commands opens settings, /done is contextual input. /cancel has a public fallback |
| Compatibility spellings | /setstart /setstarttext /setinvalid /setinvalidtext /setautodelete /setautodeletemin /setautodeletetime /set_auto_delete_min /setnotice /setafterdelete /setafterdeletetext /setafterdeletebutton /setafterdeletetime /set_after_delete_time /setshortener /addmod /delmod /exportfiles /pbroadcast. Both after-delete time aliases select the Auto Delete timer |

## Coverage boundaries

- **Delivery** — TestDeliveryBlinkOrder, TestFormatNoticeUTF16Offsets, TestCompactButtonsMarkup, TestPartialDeliveryStillExpires, TestAfterDeleteDeferredAndAmbiguous and TestInterruptedDeleteAndFreshClient exercise the server-side copy and deletion paths and formatting helpers. No actual file bytes passed through Vercel.
- **Communities** — inherited ForceJoin tests cover modes, button validation, labels, compact timestamps, animation frames, settings layout, media and private channel handling. A bounded animation cycle replaces the previous background loop. Live membership changes, picker behavior on different clients and repair permissions need manual acceptance.
- **Anime** — TestAnimeChannelPickerManageChatFilter, TestAnimeDestinationSeparatesCheckpoints, TestAnimeAutomationButtonAndRetry, TestAnimeDedupDoesNotSuppressNewCollection and TestAnimeEventAcrossInstances cover the picker, channel change, automation and duplicate protection. Collection panels refresh synchronously. Live Post Bot interoperation remains unverified.
- **Broadcast** — original report and retry eligibility tests remain. Integration checks pin retry, completion and cancellation across instances with three recipients. Full-scale delivery and cancellation races need load testing.
- **Panels and settings** — preserved shared helpers and original formatting tests. The matrix inventories routing, without asserting client-side rendering or exhaustive parity. Test every menu page, argument and follow-up input on an approved test bot, including moderators and banned users. Verify navigation does not mutate toggles.
- **Infrastructure** — see [results](RESULTS.md) for real MongoDB plus fake Telegram and queue tests, deferred operational validation and unresolved risks.
