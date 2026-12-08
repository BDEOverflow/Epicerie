package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

var twoRedBullsOrder = checkoutRequest{Name: "Camille", Room: "B12", Items: []checkoutItem{{"red-bull", 2}}}

type testNotifier struct {
	err    error
	orders []checkoutRequest
}

func (n *testNotifier) NotifyOrder(_ context.Context, order checkoutRequest, _ int) error {
	n.orders = append(n.orders, order)
	return n.err
}

func TestOrderCardKeepsBuyerInputInert(t *testing.T) {
	bot := &shopBot{publicURL: "https://shop.example"}
	order := checkoutRequest{Name: "Camille", Room: "@everyone`", PaymentMethod: "cash", Items: []checkoutItem{{"red-bull", 3}}}
	card := bot.orderCard(order, 450)

	var text strings.Builder
	for _, field := range card.Embeds[0].Fields {
		text.WriteString(field.Value + "\n")
	}
	for _, want := range []string{"`Camille`", "`@everyone'`", "**3 ×** Red Bull", "4,50 €"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("card misses %q:\n%s", want, text.String())
		}
	}
	if card.AllowedMentions.Parse == nil || len(card.AllowedMentions.Parse) != 0 {
		t.Errorf("mentions must be disabled, got %v", card.AllowedMentions.Parse)
	}
	if card.Embeds[0].Image.URL != "https://shop.example/order-banner.jpg" {
		t.Errorf("image = %q", card.Embeds[0].Image.URL)
	}
}

func TestOrderGoesFromTakenToDelivered(t *testing.T) {
	bot := &shopBot{guildID: "guild"}
	card := bot.orderCard(twoRedBullsOrder, 300)
	click := func(button, user string) *discordgo.InteractionResponseData {
		return bot.respond(context.Background(), &discordgo.Interaction{
			Type:    discordgo.InteractionMessageComponent,
			GuildID: "guild",
			Data:    discordgo.MessageComponentInteractionData{CustomID: button},
			Message: &discordgo.Message{ID: "order", Embeds: card.Embeds},
			Member:  &discordgo.Member{User: &discordgo.User{ID: user}},
		}).Data
	}
	fields := len(card.Embeds[0].Fields)

	for _, user := range []string{"1", "2"} {
		taken := click(takeOrderButton, user)
		status := taken.Embeds[0].Fields
		if len(status) != fields+1 || status[fields].Value != "En cours de livraison par <@1>" {
			t.Fatalf("fields = %+v", status)
		}
	}

	done := click(deliveredOrderButton, "2")
	if done.Content != "Commande livrée" || len(done.Embeds) != 0 || len(done.Components) != 0 {
		t.Fatalf("response = %+v", done)
	}
}

func TestOrderIsRefusedWhenNotificationFails(t *testing.T) {
	notifier := &testNotifier{err: errors.New("down")}
	server := &checkoutServer{stock: newTestStore(t, 3), notifier: notifier}

	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", code)
	}
	assertLevel(t, server.stock, "red-bull", 3)

	notifier.err = nil
	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)
}
