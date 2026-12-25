# Command verification, 25 December 2026

The [router](../internal/webhook/router.go) and [command definitions](../internal/services/bot_commands.go) give 25 owner menu entries including the public /start, three hidden owner commands, the alternate /commands route and contextual /done. Only /start appears in the public and moderator menus. The 19 compatibility spellings below omit the leading slash. /commands shares the /settings switch case. The dispatcher validates @username before removing the address.

The last column reports loopback results for the stated path. The expected behavior and error columns also describe source review. PASS applies to the cited assertions only. PARTIAL means a command ran with limited assertions or scale. The tests do not verify Telegram client rendering. Database columns omit normal event, session and effect bookkeeping.

| Command | Compatibility spelling | Handler | Permission | Argument | Interaction | MongoDB change | Error handling | Expected result | Test result |
|---|---|---|---|---|---|---|---|---|---|
| /start | — | HandleStartCommand | Public, gated | Optional payload | About, verify | User, delivery, expiry | Invalid payload or gate panel | Welcome or ordered retrieval | PASS LocalPublicStart, DeliverySnapshots |
| /settings | — | HandleSettingsCommand | Owner | — | Panel and callbacks | Panel reference, explicit edits | Restrict access | Open without enabling features | PASS SettingsPageReadOnly, PanelEquivalence |
| /commands | — | HandleSettingsCommand | Owner | — | Same panel | Same as settings | Restrict access | Open settings | PARTIAL CommandLegacyRoutes checks completion |
| /file | — | HandleFileCommand | Owner | — | Collect, generate | Session and files | Validate item, cancel | Store copy and link | PASS CollectionRoutes |
| /batch | — | HandleBatchCommand | Owner | — | First and last post | Session and files | Validate range, expire input | Ordered inclusive range | PASS CollectionRoutes, IDs 7 to 9 |
| /anime | — | HandleAnimeCommand | Owner | — | Pick, collect, generate, review | Destination, session, files, link receipts | Deny missing rights, review uncertainty | One post per distinct item in collection | PASS AnimeForwardAndCancel, AnimeReviewAndResume, AnimeEventAcrossInstances |
| /link_channel | — | HandleLinkChannelCommand | Private owner, hidden | — | Picker or forward | anime_links_channel | Check bot posting rights | Change future destination | PASS LinksPicker, AnimeForwardAndCancel |
| /shortener | — | HandleShortenerCommand | Owner | URL | Prompt for URL | Pending URL state | Validate provider and URL | Short URL | PASS CommandSettings, fake provider |
| /stats | — | HandleStatsCommand | Owner | — | Show, close | Read counts | Restrict access | Statistics panel | PARTIAL CommandLegacyRoutes, no full count reconciliation |
| /broadcast | — | HandleBroadcastCommand | Owner | Reply to source | Confirm or cancel | Draft, job, recipients | Require reply, guard overlap | Deliver and report | PASS BroadcastAcrossChunks, CancelQueuedDraft |
| /pin_broadcast | pbroadcast | HandleBroadcastCommand | Owner | Reply to source | Confirm or cancel | Draft, job, copy and pin states | Retain copy on pin retry | Deliver and pin | PASS DraftReplay, BroadcastResumePinCancel |
| /cancel | — | Router cancellation chain | Owner, public fallback | — | Active flow | Clear session or stop job | Fallback when idle | Invalidate pending work | PASS CommandSettings, AnimeForwardAndCancel, CancelQueuedDraft |
| /done | — | HandleSettingsInput | Owner, contextual | — | Finish animation frames | animation.frames | Requires compatible prompt | Save frames | PASS PanelEquivalence |
| /ban | — | HandleBanUser | Owner | Positive ID | Direct | banned_users | Protect owners and moderators | Block regular user | PASS CommandLegacyRoutes, ModeratorRace, IgnoreOtherBot |
| /unban | — | HandleUnbanUser | Owner | Positive ID | Direct | banned_users | Validate ID | Remove ban | PASS CommandLegacyRoutes |
| /add_mod | addmod | HandleAddMod | Owner | Positive ID | Also via settings | moderators, moderation_version | Reject banned users, duplicates and over-capacity | Assign moderator | PASS CommandLegacyRoutes, ModeratorRace |
| /del_mod | delmod | HandleDelMod | Owner | Positive ID | Also via settings | moderators | Validate ID and existence | Remove moderator | PASS CommandLegacyRoutes |
| /export | — | HandleExportDatabase | Private owner, hidden | — | Queued document | Read selected collections | Reject other chats, report errors | Export snapshot | PARTIAL CommandLegacyRoutes, small fixture |
| /export_files | exportfiles | HandleExportFiles | Private owner, hidden | — | Queued document | Read files | Same owner restriction | Files snapshot | PARTIAL CommandLegacyRoutes, small fixture |
| /set_start | setstart | HandleSetStart | Private owner | on or off | Toggle prompt | start_message.enabled | Validate toggle | Set welcome visibility | PASS CommandSettings |
| /set_start_text | setstarttext | HandleSetStartText | Private owner | Text | Caption prompt | start_message.text | Require text | Save welcome | PASS CommandSettings |
| /set_invalid | setinvalid | HandleSetInvalid | Private owner | on or off | Toggle prompt | invalid_post.enabled | Validate toggle | Set invalid-post visibility | PASS CommandSettings |
| /set_invalid_text | setinvalidtext | HandleSetInvalidText | Private owner | Text | Caption prompt | invalid_post.text | Require text | Save fallback | PASS CommandSettings |
| /set_auto_delete | setautodelete | HandleSetAutoDelete | Private owner | on or off | Toggle prompt | auto_delete.enabled, dependent after_delete | Validate toggle | Disable dependent setting on off | PASS CommandSettings, PanelEquivalence |
| /set_auto_delete_time | setautodeletemin, setautodeletetime, set_auto_delete_min, set_after_delete_time, setafterdeletetime | HandleSetAutoDeleteMin | Private owner | Minutes | Timer prompt | auto_delete.minutes | Allow listed minutes only | Change expiry timer | PASS CommandSettings accepts 15, rejects 4 |
| /set_notice | setnotice | HandleSetNotice | Private owner | Text | Notice prompt | auto_delete.notice and notice_entities | Require notice | Preserve timer variables and formatting | PASS CommandSettings, SettingTextParity |
| /set_after_delete | setafterdelete | HandleSetAfterDelete | Private owner | on or off | Toggle prompt | after_delete.enabled | Check Auto Delete | Toggle follow-up | PASS CommandSettings, PanelEquivalence |
| /set_after_delete_text | setafterdeletetext | HandleSetAfterDeleteText | Private owner | Text | Text prompt | after_delete.text | Require text | Set follow-up | PASS CommandSettings |
| /set_after_delete_button | setafterdeletebutton | HandleSetAfterDeleteButton | Private owner | Label | Label prompt | after_delete.button_text | Validate length | Change retrieval label | PASS CommandSettings |
| /set_shortener | setshortener | HandleSetShortener | Private owner | URL and token | Two inputs | shortener | Validate provider | Configure URL service | PASS CommandSettings, fake HTTP |

## How to read the evidence

Test names above omit the Test prefix. [Command tests](../internal/webhook/commands_test.go) verify all eleven direct settings commands twice, first with arguments and then through HandleDirectSettingPrompt and HandleSettingsInput across fresh app objects. Assertions check persisted fields and cleared prompts. TestCommandLegacyRoutes validates the complete canonical alias table and drives each settings alias with an @address. TestNonOwnerCommands sends restricted routes and checks zero Telegram calls and no writes in selected administrative collections. TestMenuAliases and the inherited menu tests check exposure. [Workflow tests](../internal/webhook/flow_test.go), [recovery tests](../internal/webhook/audit_test.go) and [integration fixtures](../internal/webhook/integration_test.go) provide the other route assertions.

Remaining coverage includes malformed input combinations, all settings-page permutations, moderation through every panel, group chat addressing, very large exports, every callback on a retired panel and rendering on actual Telegram clients. See the [audit](AUDIT.md).
