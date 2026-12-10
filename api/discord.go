package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	takeOrderButton      = "order:take"
	deliveredOrderButton = "order:delivered"
	refuseOrderPrefix    = "order:refuse:"

	buyerField           = "Nom"
	statusField          = "Statut"
	deliveryPersonPrefix = "En cours de livraison par "
)

type orderNotifier interface {
	NotifyOrder(context.Context, checkoutRequest, int, string) error
}

func (b *shopBot) NotifyOrder(ctx context.Context, order checkoutRequest, totalCents int, orderRef string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if _, err := b.session.ChannelMessageSendComplex(b.channelID, b.orderCard(order, totalCents, orderRef), discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("send Discord order: %w", err)
	}
	return nil
}

func (b *shopBot) orderCard(order checkoutRequest, totalCents int, orderRef string) *discordgo.MessageSend {
	payment := "Espèces à la livraison"
	if order.PaymentMethod == "online" {
		payment = "Payée en ligne (SumUp)"
	}
	var items strings.Builder
	for _, item := range order.Items {
		fmt.Fprintf(&items, "**%d ×** %s\n", item.Quantity, catalog[item.ProductID].name)
	}

	fields := []*discordgo.MessageEmbedField{
		{Name: buyerField, Value: literal(order.Name), Inline: true},
		{Name: "Salle", Value: literal(order.Room), Inline: true},
	}
	// a ping must be in the message content: Discord never notifies for a mention inside an embed
	var content string
	allowedMentions := noPings()
	// order.DeliveryPerson was checked against the deliveryPeople whitelist before the order was accepted
	if order.DeliveryPerson != "" {
		deliveryPersonValue := literal(order.DeliveryPerson)
		if id, mapped := b.deliveryPersonMentions[order.DeliveryPerson]; mapped && id != "" {
			content = "<@" + id + ">"
			deliveryPersonValue = content + " (" + deliveryPersonValue + ")"
			// pinging only the one looked-up delivery person, nobody else
			allowedMentions = &discordgo.MessageAllowedMentions{Users: []string{id}}
		}
		fields = append(fields, &discordgo.MessageEmbedField{Name: "Livreur demandé", Value: deliveryPersonValue, Inline: true})
	}
	fields = append(fields,
		&discordgo.MessageEmbedField{Name: "Commande", Value: items.String()},
		// splits the integer cents into euros and cents
		&discordgo.MessageEmbedField{Name: "Total", Value: fmt.Sprintf("**%d,%02d €**", totalCents/100, totalCents%100), Inline: true},
		&discordgo.MessageEmbedField{Name: "Paiement", Value: payment, Inline: true},
	)

	embed := &discordgo.MessageEmbed{
		Title:     "Nouvelle commande",
		Color:     0xffd200,
		Timestamp: time.Now().Format(time.RFC3339),
		Fields:    fields,
	}
	return &discordgo.MessageSend{
		Content: content,
		Embeds:  []*discordgo.MessageEmbed{embed},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Je livre", Style: discordgo.PrimaryButton, CustomID: takeOrderButton},
			discordgo.Button{Label: "Refuser", Style: discordgo.DangerButton, CustomID: refuseOrderPrefix + orderRef},
		}}},
		AllowedMentions: allowedMentions,
	}
}

func (b *shopBot) takeOrder(interaction *discordgo.Interaction) *discordgo.InteractionResponse {
	message := interaction.Message
	if message == nil || len(message.Embeds) == 0 || interaction.Member == nil || interaction.Member.User == nil {
		return nil
	}
	// two people clicking at once must not overwrite each other
	courier, _ := b.couriers.LoadOrStore(message.ID, interaction.Member.User.ID)
	log.Printf("order message %s taken by Discord user %s", message.ID, courier)

	embed := *message.Embeds[0]
	embed.Fields = append(slices.Clip(embed.Fields), &discordgo.MessageEmbedField{
		Name:  statusField,
		Value: fmt.Sprintf("%s<@%s>", deliveryPersonPrefix, courier),
	})
	return updateOrder("", []*discordgo.MessageEmbed{&embed}, oneButton("Livré", discordgo.SuccessButton, deliveredOrderButton))
}

func (b *shopBot) refuseOrder(ctx context.Context, interaction *discordgo.Interaction, orderRef string) *discordgo.InteractionResponse {
	if interaction.Message == nil || len(interaction.Message.Embeds) == 0 || b.store == nil {
		return nil
	}
	refused, err := b.store.refuseOrder(ctx, orderRef)
	if err != nil {
		log.Printf("refuse order %s: %v", orderRef, err)
		return failedReply()
	}
	if refused && interaction.Member != nil && interaction.Member.User != nil {
		log.Printf("order %s refused by Discord user %s", orderRef, interaction.Member.User.ID)
	}
	content := fmt.Sprintf("Commande de %s refusée", buyerName(interaction.Message.Embeds[0]))
	return updateOrder(content, []*discordgo.MessageEmbed{}, []discordgo.MessageComponent{})
}

// reads the names back from the card, which survives an API restart
func deliveredOrder(interaction *discordgo.Interaction) *discordgo.InteractionResponse {
	if interaction.Message == nil || len(interaction.Message.Embeds) == 0 {
		return nil
	}
	content := fmt.Sprintf("Commande de %s livrée par %s", buyerName(interaction.Message.Embeds[0]), deliveryPerson(interaction.Message.Embeds[0]))
	return updateOrder(content, []*discordgo.MessageEmbed{}, []discordgo.MessageComponent{})
}

func buyerName(embed *discordgo.MessageEmbed) string {
	for _, field := range embed.Fields {
		if field.Name == buyerField {
			return field.Value
		}
	}
	return "client"
}

func deliveryPerson(embed *discordgo.MessageEmbed) string {
	for _, field := range embed.Fields {
		if field.Name == statusField {
			return strings.TrimPrefix(field.Value, deliveryPersonPrefix)
		}
	}
	return ""
}

func updateOrder(content string, embeds []*discordgo.MessageEmbed, components []discordgo.MessageComponent) *discordgo.InteractionResponse {
	return &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{Content: content, Embeds: embeds, Components: components, AllowedMentions: noPings()},
	}
}

func oneButton(label string, style discordgo.ButtonStyle, id string) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: label, Style: style, CustomID: id},
	}}}
}

// a buyer typing @everyone as a room must not ping anyone
func noPings() *discordgo.MessageAllowedMentions {
	return &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}
}

// renders buyer input as inline code so it cannot carry links or formatting
func literal(text string) string {
	return "`" + strings.ReplaceAll(text, "`", "'") + "`"
}
