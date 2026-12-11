package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	openShopButton  = "shop:open"
	closeShopButton = "shop:close"

	shopCommandName = "epicerie"
	actionOption    = "action"
	openAction      = "ouvrir"
	closeAction     = "fermer"
)

var shopCommand = &discordgo.ApplicationCommand{
	Name:        shopCommandName,
	Description: "Voir, ouvrir ou fermer la boutique",
	Options: []*discordgo.ApplicationCommandOption{{
		Type:        discordgo.ApplicationCommandOptionString,
		Name:        actionOption,
		Description: "Laisser vide pour voir l’état",
		Choices: []*discordgo.ApplicationCommandOptionChoice{
			{Name: openAction, Value: openAction},
			{Name: closeAction, Value: closeAction},
		},
	}},
}

type shopBot struct {
	session   *discordgo.Session
	store     *stockStore
	channelID string
	guildID   string
	couriers  sync.Map
	// refunds an online order when a delivery person refuses it; nil when SumUp is not configured
	refunder orderRefunder
	// Discord user ID to ping for a delivery person's name; a name missing here is shown without a ping
	deliveryPersonMentions map[string]string
	startedAt              time.Time

	mu        sync.Mutex
	messageID string
}

// overridable with DELIVERY_PEOPLE_FILE, e.g. to point at /etc/epicerie/delivery_people.json in production
const defaultDeliveryPeopleFile = "delivery_people.json"

func newShopBotFromEnv(store *stockStore) (*shopBot, error) {
	token := strings.TrimSpace(os.Getenv("DISCORD_BOT_TOKEN"))
	channelID := strings.TrimSpace(os.Getenv("DISCORD_CHANNEL_ID"))
	if token == "" && channelID == "" {
		return nil, nil
	}
	if token == "" || channelID == "" {
		return nil, errors.New("DISCORD_BOT_TOKEN and DISCORD_CHANNEL_ID must both be configured")
	}
	deliveryPeopleFile := strings.TrimSpace(os.Getenv("DELIVERY_PEOPLE_FILE"))
	if deliveryPeopleFile == "" {
		deliveryPeopleFile = defaultDeliveryPeopleFile
	}
	deliveryPersonMentions, err := deliveryPersonMentionsFromFile(deliveryPeopleFile)
	if err != nil {
		return nil, err
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, errors.New("create Discord session")
	}
	// button clicks arrive without any intent
	session.Identify.Intents = discordgo.IntentsNone

	return &shopBot{session: session, store: store, channelID: channelID, deliveryPersonMentions: deliveryPersonMentions, startedAt: time.Now()}, nil
}

// deliveryPersonMentionsFromFile never trusts an unknown name or a malformed ID into a Discord
// mention. The file is optional: a missing one just means nobody gets pinged.
func deliveryPersonMentionsFromFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var mentions map[string]string
	if err := json.Unmarshal(data, &mentions); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for name, id := range mentions {
		if !validDeliveryPerson(name) {
			return nil, fmt.Errorf("%s: %q is not one of the delivery people", path, name)
		}
		// an empty ID just means nobody has filled it in yet: that name is shown without a ping
		if id != "" && !isDiscordSnowflake(id) {
			return nil, fmt.Errorf("%s: the ID for %q must be a Discord user ID (digits only)", path, name)
		}
	}
	return mentions, nil
}

func isDiscordSnowflake(id string) bool {
	if len(id) < 17 || len(id) > 20 {
		return false
	}
	for _, digit := range id {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// the shop must keep selling when Discord is unreachable, so failures are only logged
func (b *shopBot) start() {
	channel, err := b.session.Channel(b.channelID)
	if err != nil {
		log.Printf("read Discord channel: %v", err)
		return
	}
	b.guildID = channel.GuildID

	b.session.AddHandler(func(session *discordgo.Session, event *discordgo.InteractionCreate) {
		response := b.respond(context.Background(), event.Interaction)
		if response == nil {
			return
		}
		if err := session.InteractionRespond(event.Interaction, response); err != nil {
			log.Printf("answer Discord button: %v", err)
		}
	})
	if err := b.session.Open(); err != nil {
		log.Printf("connect Discord bot: %v", err)
		return
	}
	// registered on this server only, where it shows up at once
	if _, err := b.session.ApplicationCommandCreate(b.session.State.User.ID, b.guildID, shopCommand); err != nil {
		log.Printf("register /%s: %v", shopCommandName, err)
	}
	b.announce()
}

func (b *shopBot) announce() {
	b.mu.Lock()
	defer b.mu.Unlock()

	open, err := b.store.isOpen(context.Background())
	if err != nil {
		log.Printf("read shop state: %v", err)
		return
	}
	embeds, components := b.status(open)
	message, err := b.session.ChannelMessageSendComplex(b.channelID, &discordgo.MessageSend{Embeds: embeds, Components: components})
	if err != nil {
		log.Printf("announce on Discord: %v", err)
		return
	}
	b.messageID = message.ID
}

// keeps the announcement truthful when the state changes elsewhere
func (b *shopBot) refresh() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.messageID == "" {
		return
	}
	open, err := b.store.isOpen(context.Background())
	if err != nil {
		log.Printf("read shop state: %v", err)
		return
	}
	embeds, components := b.status(open)
	edit := &discordgo.MessageEdit{Channel: b.channelID, ID: b.messageID, Embeds: &embeds, Components: &components}
	if _, err := b.session.ChannelMessageEditComplex(edit); err != nil {
		log.Printf("update Discord status: %v", err)
	}
}

func (b *shopBot) status(open bool) ([]*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	title, color := "Épicerie fermée", 0xc8282e
	button := discordgo.Button{Label: "Ouvrir la boutique", Style: discordgo.SuccessButton, CustomID: openShopButton}
	if open {
		title, color = "Épicerie ouverte", 0x157a43
		button = discordgo.Button{Label: "Fermer la boutique", Style: discordgo.DangerButton, CustomID: closeShopButton}
	}
	embed := &discordgo.MessageEmbed{
		Title:       title,
		Color:       color,
		Description: "Serveur démarré.",
		Timestamp:   b.startedAt.Format(time.RFC3339),
	}
	return []*discordgo.MessageEmbed{embed}, []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{button}},
	}
}

// respond handles a command or button click and returns what Discord should show, or nil to ignore it.
// Anyone on the server may use them: it is private to the shop team.
func (b *shopBot) respond(ctx context.Context, interaction *discordgo.Interaction) *discordgo.InteractionResponse {
	if interaction.GuildID != b.guildID {
		return nil
	}

	if interaction.Type == discordgo.InteractionMessageComponent {
		customID := interaction.MessageComponentData().CustomID
		switch customID {
		case takeOrderButton:
			return b.takeOrder(interaction)
		case deliveredOrderButton:
			return deliveredOrder(interaction)
		}
		if strings.HasPrefix(customID, refuseOrderPrefix) {
			orderRef := strings.TrimPrefix(customID, refuseOrderPrefix)
			if orderRef != "" {
				return b.refuseOrder(ctx, interaction, orderRef)
			}
		}
	}

	var action string
	var responseType discordgo.InteractionResponseType
	switch interaction.Type {
	case discordgo.InteractionMessageComponent:
		responseType = discordgo.InteractionResponseUpdateMessage
		// each button names the state it wants, so clicking an old message cannot flip it back
		switch interaction.MessageComponentData().CustomID {
		case openShopButton:
			action = openAction
		case closeShopButton:
			action = closeAction
		default:
			return nil
		}
	case discordgo.InteractionApplicationCommand:
		responseType = discordgo.InteractionResponseChannelMessageWithSource
		command := interaction.ApplicationCommandData()
		if command.Name != shopCommandName {
			return nil
		}
		for _, option := range command.Options {
			if option.Name == actionOption {
				action = option.StringValue()
			}
		}
	default:
		return nil
	}

	if action == openAction || action == closeAction {
		if err := b.store.setOpen(ctx, action == openAction); err != nil {
			log.Printf("set shop state from Discord: %v", err)
			return failedReply()
		}
		if interaction.Member != nil && interaction.Member.User != nil {
			log.Printf("shop action %q from Discord user %s", action, interaction.Member.User.ID)
		}
		go b.refresh()
	}

	open, err := b.store.isOpen(ctx)
	if err != nil {
		log.Printf("read shop state: %v", err)
		return failedReply()
	}
	embeds, components := b.status(open)
	return &discordgo.InteractionResponse{
		Type: responseType,
		Data: &discordgo.InteractionResponseData{Embeds: embeds, Components: components},
	}
}

func failedReply() *discordgo.InteractionResponse {
	return &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: "Action impossible.", Flags: discordgo.MessageFlagsEphemeral},
	}
}
