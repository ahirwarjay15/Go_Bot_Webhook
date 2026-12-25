# Input archive inventory

Static scan of every input file before edits. Line references include finite loops, test code and false positives. See PARITY.md for dispositions.

### .dockerignore

7 lines · SHA256 `3054df159a119e9488689cdbb3fb6ad945b31070127b68521dc3e29880c2a2e5`

### .env.example

17 lines · SHA256 `521c412d8aea2fed2f824eb2e73debd7f11126384b498e10b003f9a91f4e7595`

### .github/workflows/ci.yml

55 lines · SHA256 `8028af6d63719f0451d706bf8d718b17f360a61b2b2a913c7a315e4fc3d9251f`

Process lifetime and synchronization candidates at original lines 25, 27, 29, 31, 33, 35, 51, 53

### .github/workflows/generate-go-sum.yml

39 lines · SHA256 `41102e30a768d5bd5ea379ab83aae271bdbbecb46b7b9fa67aacd91d3d404d7a`

Process lifetime and synchronization candidates at original lines 17, 28, 38

### .gitignore

11 lines · SHA256 `3e30244547549ca399c93d745dd279f2ee1cde9598470175c2056b97728c3410`

### Dockerfile

15 lines · SHA256 `15c1af538356332d7be0c8e9b4ea89b5982257f9301d4a870b17471387e1e927`

Process lifetime and synchronization candidates at original lines 5, 7

### README.md

295 lines · SHA256 `219f983c63f1ab407005d6781239cb6b0cdd1663152454c0e12f43d927ba1728`

Process lifetime and synchronization candidates at original lines 95, 96, 102, 139, 224, 254, 255, 256

### cmd/bot/main.go

584 lines · SHA256 `8b27968ca1bf977ba17f3d7b9b4e42658d2e40172a57e54430b3daad9fbc9d97`

Functions parseLogLevel, newHealthHandler, startHealthServer, retryDatabaseConnect, connectDatabaseWithRetry, runWorkerSafely, superviseWorker, retryCutoff, runDailyDatabaseCleanupWorker, isAnimeChat, buildDispatcher, main

Collections broadcast_drafts

Process lifetime and synchronization candidates at original lines 87, 89, 98, 110, 138, 153, 184, 194, 487, 511, 531, 552, 564, 574, 576

### cmd/bot/main_test.go

155 lines · SHA256 `e94d9392ada618afbdbe1eeda6cb1d20fadcf216394953081481d7451825ba34`

Functions TestPythonParityCancelCommandReachesActiveWorkflowBeforeCatchAll, TestPythonParityHealthReadinessStatus, TestPythonParityDatabaseStartupUsesBoundedBackoff, TestPythonParityDatabaseStartupPropagatesCancellation, TestPythonParityWorkerSupervisorContainsWorkerPanic, TestPythonParityInvalidPostRunsAfterActiveMessageHandlers, TestCleanupCutoffMissedDays, TestHealthReportsInterruptedPollingAndRecovery

Process lifetime and synchronization candidates at original lines 136

### deploy/file-bot.service.example

18 lines · SHA256 `39cb72bda2b8803f4862ddff43597d4768ea9096979b90eb71486c576ebc3069`

### go.mod

21 lines · SHA256 `dff2bd54a9f70b7a468a5ab4e2cdad34f95b170d97d192dee969a9c5903d5723`

Process lifetime and synchronization candidates at original lines 3

### go.sum

28 lines · SHA256 `77a23e64f289412513ceee3771c11c5a10164ab9642f72e16657d49e3167f3d1`

### internal/config/config.go

197 lines · SHA256 `1bd923b991c12fe95f1d66240d3a64eec037cb6ba8d864bafc1a0708f6046538`

Functions OwnerID, ParseOwnerIDs, lookupEnvInsensitive, Load, GetSettings

Process lifetime and synchronization candidates at original lines 18, 194

### internal/config/config_test.go

117 lines · SHA256 `2f40dc8c6abe43802d8b19354d5d291727b0f6840843f4d34f37751bb1462874`

Functions TestParseOwnerIDs, TestLoadMergesNumberedOwners, TestSourceChannelAliasUsesPythonAliasPrecedence, TestPythonParityOwnerAliasesMergeAndDeduplicate, TestPythonParityEnvironmentNamesAreCaseInsensitive

### internal/database/connection.go

227 lines · SHA256 `4a4fda0ba2604d18fa6cda7a9896136c96fb9a394ed998d6b5b26e4890eb8162`

Functions CleanupCompletedTransients, NewDatabase, Connect, Close

Collections broadcast_drafts, broadcast_jobs, broadcast_recipients, delivery_requests, files, force_join_links, moderators, settings, tasks

### internal/database/files.go

410 lines · SHA256 `f41c791d563f087f5e314da062e3496fe4c7085b31c9ecf40391bce554b96f36`

Functions randomCode, IsAlphaNumASCII, BuildDeeplinkToken, NewFileRepository, ReserveCode, insertUnique, SaveFile, GetFile, IsBatchRecord, SaveBatch, GetBatch, SaveUser, IsBanned, GetSetting, SetSetting, ToInt64, AsMap, AsSlice, normalizeBSONValue, BSONToJSON

Collections files, settings

### internal/database/files_test.go

48 lines · SHA256 `6e02b6ad95179104196aec6c18d5900ab4ee250ef4cb7f47d0e7feb20b7a2536`

Functions TestIsBatchRecordAllPythonLegacyFormats, TestAsMapAndAsSliceNormalizePythonBSON

### internal/database/legacy_cleanup.go

5 lines · SHA256 `f09b2a2ca3c2375808d811746c8956d021b97becabd38c4a03b9c91b9ef7b981`

### internal/database/users.go

684 lines · SHA256 `176181252d93b7f437c5e3c6c5f9b89428df354ea442f77716828d00cdc30403`

Functions mustObjectID, splitIDs, idPattern, joinWithoutIDExpression, countIDsExpression, userLock, IsBannedCached, LoadBannedUserCache, addActiveUser, RegisterActiveUser, SetUserBanned, CountActiveUsers, CountUserTotals, indexNames, initializeUserStorage, MigrateUserStorage

Collections banned_users, broadcast_recipients, system_migrations, users

Process lifetime and synchronization candidates at original lines 27, 30, 31, 129, 165, 202, 225, 240, 339, 456, 514

### internal/database/users_test.go

66 lines · SHA256 `6ecad5ba75f240b0f4a5574a017925365f073f5aba42cb92b2582d30917e85fd`

Functions TestPythonParityUserStorageConstantsAndLegacyIDFormats, TestPythonParityUserIDPatternMatchesWholeCommaDelimitedID, TestPythonParityBannedUserCache

Process lifetime and synchronization candidates at original lines 51, 56

### internal/fsm/memory.go

122 lines · SHA256 `30cd63be51fe78f1bc5b1ad262d0e2ee3931d1300d879de51a82847881427088`

Functions NewMemoryStorage, GetState, SetState, GetData, SetData, UpdateData, Clear, ExpireBatch, LockOwner

Process lifetime and synchronization candidates at original lines 22, 23, 41, 63, 77, 95, 103, 120

### internal/fsm/memory_test.go

38 lines · SHA256 `9dbc120ea69f209dbf3a19b7bfe03eabeb4f1ff4dcf6780b27a31a339159fd83`

Functions TestBatchTimerIsolation, TestOwnerTransitions

Process lifetime and synchronization candidates at original lines 26

### internal/handlers/about.go

13 lines · SHA256 `13db0554f9e1522837722a60a0aeadf57765894d1f7a268924666e1506b95b98`

### internal/handlers/access_test.go

164 lines · SHA256 `6dac8b07797895970c5efac5d02a116c00669fcfeaaf02ee10df404d4c7a2362`

Functions TestAdminCommandsRejectNonOwnerBeforeIO, TestStaleCollectionPanel, TestOwnerPanelFormatting, TestAnimeAutomationButtonAndRetry, TestSettingsHomeActualIdentityAndPlaceholder, TestAnimeStableMediaAndOriginIdentity, TestAnimeDedupDoesNotSuppressNewCollection, TestAnimeLegacySessionCheckpointAge, TestAnimeDestinationSeparatesCheckpoints, TestAnimeChannelPickerManageChatFilter

### internal/handlers/admin.go

415 lines · SHA256 `2fa233ebf37a7ba6ec7129ce74f5bfb8ffad7b09838344162ef9841c89d4951e`

Functions parsePositiveIDArg, HandleBanUser, HandleUnbanUser, HandleAddMod, HandleDelMod, BuildStatsText, HandleStatsCommand, HandleStatsCallback, exportDatabaseCollections, HandleExportDatabase, HandleExportFiles

Collections moderators

### internal/handlers/anime.go

664 lines · SHA256 `d142e6594bca105a11b74eacddc4006fae6b23edc6760b1631aa6c0ba9649e7a`

Functions animePanelKeyboard, orderedAnimeItems, animeSendMessage, animeSendMessageMode, animeFloodWaitDuration, animeRetryStep, clearAnimeCollectionUI, scheduleAnimePanel, HandleAnimeCommand, HandleAnimeCancel, HandleAnimeCallback, pauseAnimeGeneration, runAnimeGeneration, shouldReceiveAnimeMessage, HandleAnimeMessageInput

Collections anime_generation_sessions

Process lifetime and synchronization candidates at original lines 58, 61, 62, 64, 65, 92, 95, 100, 107, 112, 127, 142, 150, 186, 191, 193, 415, 442, 599, 602, 607

### internal/handlers/anime_channel.go

206 lines · SHA256 `5e38bdf81945d7a56f057c2cca05ef4ea091eea9bc3784f8f041cfa9c1de03a7`

Functions animeChannelFilter, LoadAnimeLinksChannel, IsAnimeLinksChannel, animeChannelPickerKeyboard, beginAnimeChannelSetup, HandleLinkChannelCommand, HandleAnimeChannelCancel, HandleAnimeChannelInput

Collections anime_generation_sessions, settings

Process lifetime and synchronization candidates at original lines 23

### internal/handlers/anime_delivery.go

300 lines · SHA256 `611865c02ee1946ecc88f26cccf45cb50491a80760065588625d2b7d36c745f0`

Functions animeSessionKey, animeCollectionScope, createAnimeSession, animeMediaIdentity, animeItemIdentity, Error, animeDeliveryKey, animeLegacyRecordBelongsToSession, animeSessionDeliveryKey, updateAnimeLink, animeDefiniteRejection, resolveAnimeLinkReview, publishAnimeLink, deliverAnimeLink

Collections anime_generation_sessions, anime_link_deliveries

Process lifetime and synchronization candidates at original lines 98, 217

### internal/handlers/batch.go

336 lines · SHA256 `77779eddecf34d66c7b3da542d2b153357223e171e980e4145de0166446cea5b`

Functions batchSessionToken, scheduleBatchSessionExpiry, touchBatchSession, botCanAccessChannel, parseBatchMessageRef, HandleBatchCommand, HandleBatchCancel, HandleBatchInput

Collections files

Process lifetime and synchronization candidates at original lines 39

### internal/handlers/broadcast.go

795 lines · SHA256 `54eaab586cbef2d77e13a4d75a888c78ab665095abcd5a575a847ea6a22a7be0`

Functions eligibleBroadcastRecipientFilter, broadcastRetryWaitDuration, broadcastToken, FormatBroadcastReport, BroadcastConfirmationKeyboard, HandleRemoveBotPinServiceMessage, HandleBroadcastCommand, retryFailedBroadcastKeyboard, mergeBroadcastCounts, HandleBroadcastCallback, deliverBroadcastRecipient, deferredRecipient, broadcastFailureStatus, recoverBroadcasts, loadBroadcastRecipients, RunBroadcastWorker

Collections broadcast_drafts, broadcast_jobs, broadcast_recipients, users

Process lifetime and synchronization candidates at original lines 506, 517, 532, 630, 666, 772, 776

### internal/handlers/broadcast_test.go

99 lines · SHA256 `0475d50423ae562a5e9bc70a01aa4e0c374ec7a0499d067905992e0377a1f2d4`

Functions TestPythonParityBroadcastRecipientRetryEligibility, TestPythonParityBroadcastRetryWaitUsesUTCAndMinimumDelay, TestPythonParityBroadcastReportSeparatesBlockedAndOtherErrors, TestPythonParityBroadcastConfirmationHasOnlyConfirmAndCancel, TestPythonParityBroadcastFailedRetryIsIsolatedFromSuccessfulAndBlockedRecipients, TestPythonParityBroadcastRetryReportMergesPriorSuccessfulCounts

### internal/handlers/direct_settings.go

128 lines · SHA256 `819aab9860e6b673efe151705269623925c1e51825585c95895843d9b7b7219f`

Functions preserveAfterDeleteTasks, setAutoDeleteEnabled, setAfterDeleteEnabled, HandleDirectSettingPrompt, handleDirectSettingInput

Collections settings, tasks

### internal/handlers/file.go

532 lines · SHA256 `c8be2813963a49143cf243b7d7191f17ca38bf04065fba66e02371a6aa611ea4`

Functions filePanelKeyboard, copyLinkKeyboard, extractForwardChannelOrigin, sourceChannelMessageID, extractCompactURLButtons, safeDeleteMessage, clearFileCollectionUI, showFilePanel, HandleFileCommand, HandleFileCancel, currentCollectionPanel, HandleFileCallback, handleFileGenerate, HandleFileMessageInput

Collections files

Process lifetime and synchronization candidates at original lines 330, 335

### internal/handlers/handlers_test.go

101 lines · SHA256 `c8b663082dff7a394b5ac0c6814214cdf631e7a598db3f8adc16e36178e5dad8`

Functions TestDeeplinkTokenFormat, TestNormalizeAnimationConfig, TestSettingsHelpers, TestFormatBroadcastReport, TestEnsureDefaultQuoteFormat, TestBotFullNameFallback, TestMaybeInaccessibleToMessageAcceptsPointer, TestMaybeInaccessibleToMessageAcceptsValue

### internal/handlers/local_test.go

372 lines · SHA256 `2248be983dbf6a79caf406c23ca5dceff11135abd14c5da20ef38427f94bf4b8`

Functions TestLocalDeliveryAndWorkers, TestLocalLegacyProtection, TestLocalPublicStart, TestLocalAnimeDestinationJournal

Collections anime_generation_sessions, anime_link_deliveries, broadcast_drafts, files, moderators, tasks, users

Process lifetime and synchronization candidates at original lines 55, 60, 97, 136, 137, 146, 162, 213, 217, 252

### internal/handlers/measure_test.go

226 lines · SHA256 `33dd4c9be945c8498547f6ca3ad2f07d4fa6a47a6841bfd45f058bdb92cc5c83`

Functions Read, Write, DialContext, stats, TestLocalMeasure, measureWorkload, TestPollMeter

Collections broadcast_drafts, settings, users

Process lifetime and synchronization candidates at original lines 91, 92, 93, 94, 121, 125, 131, 173, 202, 203, 209, 213, 214, 215, 216, 222

### internal/handlers/misc.go

307 lines · SHA256 `dd2a01cdc4f3686cace777b0fad6fea19d00db070cddba881b770b7b55657f17`

Functions userMentionHTML, invalidUserMentionHTML, renderCommonVariables, RenderCommonVariables, renderInvalidText, aboutBackMarkup, invalidMarkup, editAboutPost, CancelFallback, HandleInvalidPost, HandleInvalidAbout, HandleInvalidAboutBack

Collections settings

### internal/handlers/parity_test.go

518 lines · SHA256 `c428fab750e598fc3dc3c8d6c64d2e730c2ec52ac8545cd52c897712f4b93c7d`

Functions TestPythonParityForceJoinModeAndLabels, TestPythonParityForceJoinSignatureAndButtonValidation, TestPythonParityStartKeyboardRows, TestPythonParityCommonVariablesEscapeAndLink, TestPythonParityShortenerTargetValidation, TestPythonParityCustomButtonSettingsLayout, TestPythonParityAnimationNormalizationPreservesCanonicalFrames, TestPythonParityAnimationSettingsPage, TestPythonParityForceJoinOtherLinksAndPrivateChatDetection, TestPythonParityPendingRequestExpiryRequiresCompactTimestamp, TestPythonParityTimeLabelsAndForceJoinButtonLimits, TestPythonParityShortenerTargetCommandAndPlainDomain, TestPythonParitySettingsHomeDescriptionKeepsItalicMarkup, TestPythonParityAnimeOriginalMessageOrdering, TestPythonParityAnimeFloodControlWait, TestPythonParityCollectionAndBatchLimits, TestPythonParityForceJoinMediaLegacyPosterAndLimit, TestPythonParityForceJoinOtherURLNormalization, TestPythonParityAnimeRouterPassesCommandsAndOtherChatsThrough, TestPythonParityFormattedInputPreservesTelegramEntitiesAndUTF16Offsets, TestPythonParityStartStatusAndAfterDeleteSettingsPages, TestPythonParityAnimationModeCycleAndSpeedBounds, TestPythonParityForceJoinChannelButtonFallbackAndResolvedURL, TestPythonParityInvalidPostMentionsFirstNameOnly, TestPythonParityEffectiveForceJoinChannelsAndEnvironmentFallback

### internal/handlers/settings_callbacks.go

1289 lines · SHA256 `30e22c43738a70e5902fca5d7a07163dd294e34b3c56ed770bd00a59eb6079e7`

Functions userFullName, botFullName, truncateRunes, HandleSettingsCallback

Collections moderators, settings

### internal/handlers/settings_common.go

932 lines · SHA256 `98f784d311eafc4ced962ff696fec9308780f86403ad026f2a98396ae89748cb`

Functions editMessageTextWithContext, editMessageText, MaybeInaccessibleToMessage, ShortenerValidationError, NormalizeHTTPURL, NormalizeForceJoinOtherURL, UnicodeButtons, EntitiesToHTML, FormattedInputText, PlainPreview, ValidButtonText, NextAnimationMode, ForceJoinModeForChat, SaveForceJoinChannelLabel, PatchSetting, TimeLabel, TimeWords, CustomButtonSettingsRows, SettingsKB, FormatSettingsPage, FormatInputPrompt, TrackTemporaryPrompt, TrackedAnswer, ShowInputPrompt, ClearStatePreservingPrompts, RemoveTemporaryPrompts, RemoveInputPrompt, EditSettingsPage, RefreshSettingsPanel, RefreshAnimationPanel, RefreshMediaParentPanel, FinishInputPanel, hasMediaPoster, dismissReplyKeyboard, forceJoinChatPickerKeyboard, RefreshButtonPanel, RefreshAutoButtonPanel

Collections settings

### internal/handlers/settings_input.go

1448 lines · SHA256 `f747e6256d37285e36a25db2c38a2c2b5b6d675b932a67760530df1e8a192027`

Functions HandleSettingsCancel, HandleButtonSettingsReplyKeyboard, HandleSettingsInput, cancelForceJoinSetup, splitCommandArg, HandleSetStart, HandleSetStartText, HandleSetInvalid, HandleSetInvalidText, HandleSetAutoDelete, HandleSetAutoDeleteMin, HandleSetNotice, HandleSetAfterDelete, HandleSetAfterDeleteText, HandleSetAfterDeleteButton, HandleSetShortener

Collections moderators, settings

### internal/handlers/settings_render.go

755 lines · SHA256 `73a71373d592bd5f34469ec1d2e76ecccdc7acc1919b16ff983831472dc0f6d9`

Functions settingsHomeKB, botDisplayNameLink, settingsHomeText, RenderSettingsHome, BuildForceJoinPage, RenderForceJoin, RenderForceJoinMedia, RenderForceJoinMediaItem, RenderForceJoinMessage, invalidCaptionPageText, startCaptionPageText, RenderInvalidText, StartStatusLines, RenderStart, RenderStartText, RenderStartButton, RenderStartPoster, BuildAnimationPage, RenderAnimation, getAutoDeleteMinutesInt, RenderAuto, RenderAutoTime, RenderAutoMessage, RenderAutoButtons, BuildAfterPage, RenderAfter, RenderInvalid, RenderInvalidButton, RenderPoster, RenderAbout, RenderShortener, customButtonsSlice, RenderCustomButtons, RenderMods, SendButtonSettingsReplyPanel, HandleSettingsCommand

Collections moderators, settings

### internal/handlers/shortener.go

174 lines · SHA256 `b8954aa114ca37d5c6cf08f95d2617db625a96f96ffbea396ea84978d7101aed`

Functions ExtractShortenerTarget, shortenAndReply, HandleShortenerCommand, HandleShortenerCancel, HandleShortenerURLInput

Collections settings

### internal/handlers/start.go

2011 lines · SHA256 `538be9e72b8eece73145cf0c37bfc443972b07569219e3fcf75b6a0f72c83dea`

Functions stop, markCycle, BuildStartMarkup, EnsureDefaultQuoteFormat, joinSignature, EffectiveForceJoinChannels, AnimationFrameText, NormalizeAnimationConfig, ForceJoinMediaItems, SelectForceJoinMedia, toFloat64, persistNormalizedAnimIfNeeded, LoadGateSettings, LoadAnimationConfig, LoadForceJoinInviteLinks, ForceJoinButtonLabel, BuildForceJoinChannelButton, BuildForceJoinOtherLinkButtons, isUnusableInviteErr, retireLegacyForceJoinLinks, EnsureForceJoinLink, ResolveForceJoinButtonTarget, isPrivateChatType, CleanupExpiredPendingJoinRequests, CleanupPendingJoinRequestsForChannel, pendingRequestIsRecent, JoinStatus, cancelGateAnimation, startGateAnimation, waitForGateAnimationMinimumCycle, sendForceJoinPost, editForceJoinPost, buildForceJoinMarkup, GateOrPrompt, cleanupPreviousFileCollection, deleteStartCommandAfter, DeliverPayload, HandleStartCommand, HandleAfterDeleteRemove, HandleStartAbout, HandleStartAboutBack, HandleChatJoinRequest, HandleChatMember, hasCallback, HandleForceJoinRepair, HandleForceJoinCheck

Collections force_join_links, pending_join_requests, settings

Process lifetime and synchronization candidates at original lines 59, 60, 61, 74, 77, 78, 877, 880, 971, 980, 986, 991, 1046, 1050, 1070, 1078, 1099, 1142, 1177, 1400, 1806, 1809, 1820, 1912, 1914, 1918

### internal/services/bot_commands.go

152 lines · SHA256 `02afb10b2adb1748a291cd46745faec0985d43ec0561db98c215833d553a367e`

Functions SetUserCommands, ConfigureBotCommands, CanonicalCommand

Collections moderators

### internal/services/bot_identity.go

53 lines · SHA256 `6acde98de99edcaff5b37d2746faaaf6926371f5a6739133973a633497ca9581`

Functions validBotIdentity, GetBotIdentity

Process lifetime and synchronization candidates at original lines 12, 49

### internal/services/bot_identity_test.go

55 lines · SHA256 `916bf31a6903f822d3223747b584d38b225a1561ac1cba30e2424f67775f8c39`

Functions TestGetBotIdentityReusesCachedIdentity, TestGetBotIdentityHandlesNilBot, TestGetBotIdentityRejectsDisabledTokenCheckPlaceholder

Process lifetime and synchronization candidates at original lines 12, 16, 42, 46

### internal/services/command_names_test.go

17 lines · SHA256 `5af21a08ab6b3e6a9e2f227b2c3eac3fd03c3d8907263a03e2c42331ddb459c4`

Functions TestCanonicalOwnerCommands

### internal/services/compat_fuzz_test.go

27 lines · SHA256 `ea59392d064b73475972d5789e3e2b60d62f2765d43e4d156b223ad847b5b20b`

Functions FuzzStoredMessageIDs

### internal/services/delivery.go

1032 lines · SHA256 `27502340f9fd7b71a91d62422cb48a523643abc94a75e64705e7a1d33b8f5279`

Functions randomURLSafeToken, asTimeUTC, ClaimDeliveryRequest, FinishDeliveryRequest, scheduledMessageIDChunks, DeleteScheduledMessages, autoDeleteMinutes, utf16Units, FormatNotice, CompactButtonsMarkup, stringSlice, StoredMessageIDs, parseMarkupFromBSON, DeliverReference, DeliverBatch, DeliverItems, RetryExhaustedAutoDeleteTasks, RecoverDeliveries, RunTaskWorker, expiryFailure

Collections delivery_requests, settings, tasks

Process lifetime and synchronization candidates at original lines 201, 777, 788, 803, 838

### internal/services/delivery_blink.go

34 lines · SHA256 `561e30d11ec6214c8f5bbdedb89bf8a11dc66bf8fcdfa4e7af8f11a58489c8ed`

Functions WithDeliveryBlink, sendDeliveryBlink

Process lifetime and synchronization candidates at original lines 27

### internal/services/delivery_blink_test.go

46 lines · SHA256 `c852d95d5aa37bb120036fe997f6af13f3e00cbd3e00891cbfef618891b403ea`

Functions TestDeliveryBlinkOrder

Process lifetime and synchronization candidates at original lines 16, 20, 43

### internal/services/flood.go

125 lines · SHA256 `c82b01d551d1a14f51e29635ea1040fcaa532aefae6becf027d2f834e71642d1`

Functions CustomContent, DurableRetry, wait, do, attachLease

Collections service_locks

Process lifetime and synchronization candidates at original lines 32, 40, 44, 58, 71, 81

### internal/services/flood_test.go

125 lines · SHA256 `46f1d5fb2d8560305ebd8a6e889fa6bf2e805b33e35c1135cf71ea2d86bfe0fa`

Functions rejected, TestFloodWaitRepeatedAndShared, TestAmbiguousRequestNeverReplayed, TestTypedEntitiesAreNeverReformatted, TestFinalExpiryFloodDoesNotSpendRetry, TestFloodWaitDiagnosticsOncePerDeadline

Process lifetime and synchronization candidates at original lines 52, 104, 107

### internal/services/lease_local_test.go

63 lines · SHA256 `7c40f59c818c63ffccf0168133ef3e5c457ad9ac5e3ddd8c2c25d47728e63921`

Functions TestLocalLeaseAndRestart

Collections service_locks

Process lifetime and synchronization candidates at original lines 26, 29, 45

### internal/services/links.go

467 lines · SHA256 `3323db7757f5ba9883a16da363e1c8df5b9c79ab2373bae2dc13824a7a13f90b`

Functions isPublicIP, NormalizedProviderURL, isHTTPURL, extractShortURL, providerAddress, fetchShortener, linkCacheKey, cacheGet, cacheSet, ShortenURL, GetShortlink

Process lifetime and synchronization candidates at original lines 34, 290, 305

### internal/services/permissions.go

24 lines · SHA256 `04d317b96bfc25bbb611d4bdf55a8d02c8a6ac864fe9d0ded8a05e50e2374860`

Functions IsOwner, IsBanned

### internal/services/polling_lease.go

196 lines · SHA256 `7623f8496aaa5e3872d3348c5c1734c922173d5041310f1b86222014ba180b93`

Functions pollingLeaseClaimFilter, pollingLeaseRenewFilter, claimPollingLease, renewPollingLease, RunPollingWithLease

Collections service_locks

Process lifetime and synchronization candidates at original lines 33, 67, 68, 70, 79, 97, 98, 103, 104, 119, 136, 172

### internal/services/polling_lease_test.go

27 lines · SHA256 `493ca6fe776d00b40db5e7dc9a993d0da77e36528a588e0228f09df22530f090`

Functions TestPythonParityPollingLeaseConstantsAndClaimFilter, TestPythonParityPollingLeaseRenewRequiresCurrentOwnerAndUnexpiredLease

Process lifetime and synchronization candidates at original lines 10, 21

### internal/services/provider_test.go

25 lines · SHA256 `3dc81e38c73acdf82b933b75e5c30eb2fd6ef99638b8df644f68168d3961246e`

Functions TestResolvedProviderAddress

### internal/services/services_test.go

244 lines · SHA256 `b176c4e89e27343a60cf0ddad99a2343ea4ab3dd82c5a1687338b030cce3514e`

Functions TestNormalizeTelegramText, TestFormatNoticeUTF16Offsets, TestCompactButtonsMarkup, TestNormalizedProviderURLBlocksPrivate, TestFormatNoticeHandlesNestedBSOND, TestStoredMessageIDsPreservesLegacyDictOrder, TestPythonParityShortenerProviderNormalization, TestPythonParityShortenerResponseShapesAndErrors, TestPythonParityShortenerRejectsUnsafeProviderTargets, TestPythonParityAutoDeleteMinutesAndNoticeTimer, TestPythonParityNoticeEntityShiftAfterTimerPlaceholder, TestPythonParityScheduledDeletionChunksAt100AndDeduplicates

### internal/services/text_format.go

78 lines · SHA256 `9ef3668070ca968198690707126e3e01e4e95f95461c719586f5a96a38bb3bbe`

Functions replaceSingleStarItalic, NormalizeTelegramText

### internal/services/text_format_test.go

33 lines · SHA256 `4881198eaa6b3e0dc90462cdd176bd9da503b74d5cb14c41818955a3ebdef19c`

Functions TestPythonParityTelegramMarkdownNormalization, TestPythonParityTelegramMarkdownDoesNotItalicizeDoubleStarsOrCrossLines

### internal/services/tg_helpers.go

242 lines · SHA256 `003ba83c6de41e8625271c75940a6012d9a34c89949801c73b83715fa963b818`

Functions NewNoPreviewBotClient, RequestWithContext, Error, Unwrap, applyDefaultItalicToPlainText, RetryAfterSeconds, IsTelegramForbidden, IsTelegramBadRequest, IsTelegramAPIError, GetChatByRef, IsJoined, GetChatMemberByRef

### internal/services/tg_helpers_test.go

28 lines · SHA256 `a1fdb5024f6858a0e601beb0b6e3ff9cd68fea6d0063a012af4b104a57c969e2`

Functions TestApplyDefaultItalicToPlainText

