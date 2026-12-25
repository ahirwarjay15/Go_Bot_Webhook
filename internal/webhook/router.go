package webhook

import (
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/fsm"
	bothandlers "github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"strings"
)

func isAnimeChat(b *gotgbot.Bot, ctx *ext.Context, destination int64) bool {
	if ctx.EffectiveChat != nil && destination < 0 && destination == ctx.EffectiveChat.Id {
		return true
	}
	if ctx.CallbackQuery != nil && ctx.CallbackQuery.Message != nil {
		if destination < 0 && destination == ctx.CallbackQuery.Message.GetChat().Id {
			return true
		}
	}
	return false
}

func buildDispatcher(destination int64, onError func(error), settings *config.Settings, db *database.Database, store *fsm.MemoryStorage) *ext.Dispatcher {
	dispatcher := ext.NewDispatcher(&ext.DispatcherOpts{
		Error: func(_ *gotgbot.Bot, _ *ext.Context, err error) ext.DispatcherAction {
			onError(err)
			return ext.DispatcherActionEndGroups
		},
		MaxRoutines: ext.DefaultMaxRoutines,
	})

	guardNonAnime := func(fn func(*gotgbot.Bot, *ext.Context) error) func(*gotgbot.Bot, *ext.Context) error {
		return func(b *gotgbot.Bot, ctx *ext.Context) error {
			if isAnimeChat(b, ctx, destination) {
				return ext.EndGroups
			}
			return fn(b, ctx)
		}
	}

	// Group 0: ChatJoinRequest & ChatMember (Force Sub)
	dispatcher.AddHandlerToGroup(handlers.NewChatJoinRequest(nil, func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleChatJoinRequest(b, ctx, db)
	}), 0)
	dispatcher.AddHandlerToGroup(handlers.NewChatMember(nil, func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleChatMember(b, ctx, db)
	}), 0)

	// Group 1: Callback queries
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("anime:"), func(b *gotgbot.Bot, ctx *ext.Context) error {
		if q := ctx.CallbackQuery; q != nil && services.IsOwner(q.From.Id, settings) {
			defer store.LockOwner(q.From.Id)()
		}
		return bothandlers.HandleAnimeCallback(b, ctx, settings, db, store)
	}), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("afterdelete:remove"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleAfterDeleteRemove(b, ctx)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("start:about"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleStartAbout(b, ctx, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("start:about_back"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleStartAboutBack(b, ctx, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("forcejoin:repair:"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleForceJoinRepair(b, ctx, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("forcejoin:check:"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleForceJoinCheck(b, ctx, settings, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("file:"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		if q := ctx.CallbackQuery; q != nil && services.IsOwner(q.From.Id, settings) {
			defer store.LockOwner(q.From.Id)()
		}
		return bothandlers.HandleFileCallback(b, ctx, settings, db, store)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("stats:show"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleStatsCallback(b, ctx, settings, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("stats:ok"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleStatsCallback(b, ctx, settings, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("settings:"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		if q := ctx.CallbackQuery; q != nil && services.IsOwner(q.From.Id, settings) {
			defer store.LockOwner(q.From.Id)()
		}
		return bothandlers.HandleSettingsCallback(b, ctx, settings, db, store)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Prefix("broadcast:"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleBroadcastCallback(b, ctx, settings, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("invalid:about"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleInvalidAbout(b, ctx, db)
	})), 1)
	dispatcher.AddHandlerToGroup(handlers.NewCallback(callbackquery.Equal("invalid:about_back"), guardNonAnime(func(b *gotgbot.Bot, ctx *ext.Context) error {
		return bothandlers.HandleInvalidAboutBack(b, ctx, settings, db)
	})), 1)

	// Pin service notifications can be authored by this bot. gotgbot's Message
	// handler ignores bot-authored messages by default, so register this narrow
	// filter separately and explicitly allow bot messages. This must run before
	// the general message router.
	dispatcher.AddHandlerToGroup(
		handlers.NewMessage(message.PinnedMessage, func(b *gotgbot.Bot, ctx *ext.Context) error {
			return bothandlers.HandleRemoveBotPinServiceMessage(b, ctx)
		}).SetAllowBot(true),
		2,
	)

	// Group 2: Unified message router preserving Python router order:
	// start -> file -> anime -> batch -> admin -> settings -> broadcast -> shortener -> misc
	dispatcher.AddHandlerToGroup(handlers.NewMessage(message.All, func(b *gotgbot.Bot, ctx *ext.Context) error {
		msg := ctx.EffectiveMessage
		if msg == nil {
			return nil
		}
		if isAnimeChat(b, ctx, destination) {
			return nil
		}
		isCommand := strings.HasPrefix(msg.Text, "/")
		cmd := ""
		if isCommand {
			first := strings.Fields(msg.Text)[0]
			name, target, addressed := strings.Cut(first, "@")
			if addressed {
				me, err := services.GetBotIdentity(b)
				if err != nil {
					return err
				}
				if me == nil || !strings.EqualFold(target, me.Username) {
					return nil
				}
			}
			cmd = services.CanonicalCommand(strings.ToLower(strings.TrimPrefix(name, "/")))
		}

		if msg.From != nil && services.IsOwner(msg.From.Id, settings) {
			defer store.LockOwner(msg.From.Id)()
			if running, _ := store.GetData(msg.Chat.Id, msg.From.Id)["generation_running"].(bool); running && cmd != "start" && cmd != "cancel" {
				if cmd != "" {
					_, _ = b.SendMessage(msg.Chat.Id, "Anime link generation is still running.", nil)
				}
				return nil
			}
		}
		if cmd == "start" {
			return bothandlers.HandleStartCommand(b, ctx, settings, db, store)
		}

		if msg.From == nil {
			return nil
		}
		if cmd == "cancel" {
			if !services.IsOwner(msg.From.Id, settings) {
				return bothandlers.CancelFallback(b, ctx)
			}
			if store.GetState(msg.Chat.Id, msg.From.Id) == bothandlers.StateAnimeGenerating {
				if err := bothandlers.CancelGeneration(services.RequestContext(b), db.DB, b.Id, msg.From.Id, store); err != nil {
					return err
				}
				store.Clear(msg.Chat.Id, msg.From.Id)
				_, err := b.SendMessage(msg.Chat.Id, "Anime link creation cancelled.", nil)
				return err
			}
			if bothandlers.HandleFileCancel(b, ctx, store) {
				return nil
			}
			if bothandlers.HandleAnimeChannelCancel(b, ctx, store) {
				return nil
			}
			if bothandlers.HandleAnimeCancel(b, ctx, store) {
				return nil
			}
			if bothandlers.HandleBatchCancel(b, ctx, store) {
				return nil
			}
			if bothandlers.HandleSettingsCancel(b, ctx, store) {
				return nil
			}
			if bothandlers.HandleShortenerCancel(b, ctx, store) {
				return nil
			}
			if ok, err := bothandlers.CancelBroadcast(services.RequestContext(b), db.DB, msg.From.Id); err != nil {
				return err
			} else if ok {
				_, err = b.SendMessage(msg.Chat.Id, "Broadcast cancelled.", nil)
				return err
			}
			return bothandlers.CancelFallback(b, ctx)
		}

		if cmd == "done" && bothandlers.HandleSettingsInput(b, ctx, settings, db, store) {
			return nil
		}

		if isCommand {
			if msg.From != nil && store.GetState(msg.Chat.Id, msg.From.Id) == bothandlers.StateShortenerWaitingURL {
				store.Clear(msg.Chat.Id, msg.From.Id)
			}
			if handled, err := bothandlers.HandleDirectSettingPrompt(b, ctx, settings, db, store, cmd); handled {
				return err
			}
			switch cmd {
			case "file":
				return bothandlers.HandleFileCommand(b, ctx, settings, db, store)
			case "anime":
				return bothandlers.HandleAnimeCommand(b, ctx, settings, db, store)
			case "link_channel":
				return bothandlers.HandleLinkChannelCommand(b, ctx, settings, db, store)
			case "batch":
				return bothandlers.HandleBatchCommand(b, ctx, settings, db, store)
			case "ban":
				return bothandlers.HandleBanUser(b, ctx, settings, db)
			case "unban":
				return bothandlers.HandleUnbanUser(b, ctx, settings, db)
			case "add_mod":
				return bothandlers.HandleAddMod(b, ctx, settings, db)
			case "del_mod":
				return bothandlers.HandleDelMod(b, ctx, settings, db)
			case "stats":
				return bothandlers.HandleStatsCommand(b, ctx, settings, db)
			case "export":
				return bothandlers.HandleExportDatabase(b, ctx, settings, db)
			case "export_files":
				return bothandlers.HandleExportFiles(b, ctx, settings, db)
			case "settings", "commands":
				return bothandlers.HandleSettingsCommand(b, ctx, settings, db)
			case "broadcast", "pin_broadcast":
				return bothandlers.HandleBroadcastCommand(b, ctx, settings, db)
			case "shortener":
				return bothandlers.HandleShortenerCommand(b, ctx, settings, db, store)
			case "set_start":
				return bothandlers.HandleSetStart(b, ctx, settings, db)
			case "set_start_text":
				return bothandlers.HandleSetStartText(b, ctx, settings, db)
			case "set_invalid":
				return bothandlers.HandleSetInvalid(b, ctx, settings, db)
			case "set_invalid_text":
				return bothandlers.HandleSetInvalidText(b, ctx, settings, db)
			case "set_auto_delete":
				return bothandlers.HandleSetAutoDelete(b, ctx, settings, db)
			case "set_auto_delete_time":
				return bothandlers.HandleSetAutoDeleteMin(b, ctx, settings, db)
			case "set_notice":
				return bothandlers.HandleSetNotice(b, ctx, settings, db)
			case "set_after_delete":
				return bothandlers.HandleSetAfterDelete(b, ctx, settings, db)
			case "set_after_delete_text":
				return bothandlers.HandleSetAfterDeleteText(b, ctx, settings, db)
			case "set_after_delete_button":
				return bothandlers.HandleSetAfterDeleteButton(b, ctx, settings, db)
			case "set_shortener":
				return bothandlers.HandleSetShortener(b, ctx, settings, db)
			default:
				return nil
			}
		}

		if bothandlers.HandleFileMessageInput(b, ctx, settings, store) {
			return nil
		}
		if bothandlers.HandleAnimeChannelInput(b, ctx, settings, db, store) {
			return nil
		}
		if bothandlers.HandleAnimeMessageInput(b, ctx, settings, store) {
			return nil
		}
		if bothandlers.HandleBatchInput(b, ctx, settings, db, store) {
			return nil
		}
		if bothandlers.HandleButtonSettingsReplyKeyboard(b, ctx, settings, db, store) {
			return nil
		}
		if bothandlers.HandleSettingsInput(b, ctx, settings, db, store) {
			return nil
		}
		if bothandlers.HandleShortenerURLInput(b, ctx, settings, db, store) {
			return nil
		}

		return bothandlers.HandleInvalidPost(b, ctx, settings, db, false)
	}), 2)

	return dispatcher
}
