package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

var twoRedBullsOrder = checkoutRequest{Name: "Camille", Room: "B12", Items: []checkoutItem{{"red-bull", 2}}}

type testNotifier struct {
	err    error
	orders []checkoutRequest
}

func (n *testNotifier) NotifyOrder(_ context.Context, order checkoutRequest, _ int, _ string) error {
	n.orders = append(n.orders, order)
	return n.err
}

func TestOrderCardKeepsBuyerInputInert(t *testing.T) {
	bot := &shopBot{}
	order := checkoutRequest{Name: "Camille", Room: "@everyone`", PaymentMethod: "cash", Items: []checkoutItem{{"red-bull", 3}}}
	card := bot.orderCard(order, 450, "ref")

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
	row := card.Components[0].(discordgo.ActionsRow)
	buttons := row.Components
	if len(buttons) != 2 {
		t.Fatalf("order buttons = %d, want Je livre and Refuser", len(buttons))
	}
	refuse := buttons[1].(discordgo.Button)
	if refuse.Label != "Refuser" || refuse.Style != discordgo.DangerButton || refuse.CustomID != refuseOrderPrefix+"ref" {
		t.Errorf("refuse button = %+v", refuse)
	}
}

func TestOrderCardShowsRequestedDeliveryPerson(t *testing.T) {
	bot := &shopBot{}
	withDeliveryPerson := checkoutRequest{Name: "Camille", Room: "B12", DeliveryPerson: "Jules", Items: []checkoutItem{{"red-bull", 1}}}
	card := bot.orderCard(withDeliveryPerson, 250, "ref")

	var found bool
	for _, field := range card.Embeds[0].Fields {
		if field.Name == "Livreur demandé" {
			found = true
			if field.Value != "`Jules`" {
				t.Errorf("delivery person field = %q, want `Jules`", field.Value)
			}
		}
	}
	if !found {
		t.Fatal("card is missing the requested delivery person field")
	}

	withoutDeliveryPerson := bot.orderCard(twoRedBullsOrder, 300, "ref")
	for _, field := range withoutDeliveryPerson.Embeds[0].Fields {
		if field.Name == "Livreur demandé" {
			t.Fatal("card must not show a delivery person field when none was requested")
		}
	}
}

func TestOrderCardPingsMappedDeliveryPerson(t *testing.T) {
	bot := &shopBot{deliveryPersonMentions: map[string]string{"Jules": "123456789012345678"}}
	order := checkoutRequest{Name: "Camille", Room: "B12", DeliveryPerson: "Jules", Items: []checkoutItem{{"red-bull", 1}}}
	card := bot.orderCard(order, 250, "ref")

	if card.Content != "<@123456789012345678>" {
		t.Fatalf("content = %q, want a ping", card.Content)
	}
	if card.AllowedMentions.Users == nil || card.AllowedMentions.Users[0] != "123456789012345678" {
		t.Fatalf("allowed mentions = %+v, want only the mapped delivery person", card.AllowedMentions)
	}
	if card.AllowedMentions.Parse != nil {
		t.Fatalf("allowed mentions must not parse @everyone/@here/roles, got %+v", card.AllowedMentions.Parse)
	}

	var found bool
	for _, field := range card.Embeds[0].Fields {
		if field.Name == "Livreur demandé" {
			found = true
			if !strings.Contains(field.Value, "<@123456789012345678>") || !strings.Contains(field.Value, "`Jules`") {
				t.Errorf("delivery person field = %q, want the mention and the plain name", field.Value)
			}
		}
	}
	if !found {
		t.Fatal("card is missing the requested delivery person field")
	}
}

func TestDeliveryPersonMentionsFromFileRejectsUnknownName(t *testing.T) {
	path := writeDeliveryPeopleFile(t, `{"Robert":"123456789012345678"}`)
	if _, err := deliveryPersonMentionsFromFile(path); err == nil {
		t.Fatal("want an error for a name outside the delivery people list")
	}
}

func TestDeliveryPersonMentionsFromFileRejectsInvalidID(t *testing.T) {
	tests := []string{
		`{"Jules":"not-a-snowflake"}`,
		`{"Jules":"123"}`,
		`{"Jules":"1; DROP TABLE orders;"}`,
	}
	for _, contents := range tests {
		t.Run(contents, func(t *testing.T) {
			path := writeDeliveryPeopleFile(t, contents)
			if _, err := deliveryPersonMentionsFromFile(path); err == nil {
				t.Fatal("want an error for a malformed Discord user ID")
			}
		})
	}
}

func TestDeliveryPersonMentionsFromFileAcceptsEmptyIDAsNotYetSet(t *testing.T) {
	path := writeDeliveryPeopleFile(t, `{"Jules":""}`)
	mentions, err := deliveryPersonMentionsFromFile(path)
	if err != nil {
		t.Fatal(err)
	}

	bot := &shopBot{deliveryPersonMentions: mentions}
	order := checkoutRequest{Name: "Camille", Room: "B12", DeliveryPerson: "Jules", Items: []checkoutItem{{"red-bull", 1}}}
	card := bot.orderCard(order, 250, "ref")

	if card.Content != "" {
		t.Fatalf("content = %q, want no ping for an unset ID", card.Content)
	}
}

func TestDeliveryPersonMentionsFromFileParsesValidMapping(t *testing.T) {
	path := writeDeliveryPeopleFile(t, `{"Jules":"123456789012345678"}`)
	mentions, err := deliveryPersonMentionsFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if mentions["Jules"] != "123456789012345678" {
		t.Fatalf("mentions = %+v", mentions)
	}
}

func TestDeliveryPersonMentionsFromFileIsOptional(t *testing.T) {
	mentions, err := deliveryPersonMentionsFromFile(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mentions != nil {
		t.Fatalf("mentions = %+v, want nil for a missing file", mentions)
	}
}

func writeDeliveryPeopleFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "delivery_people.json")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOrderGoesFromTakenToDelivered(t *testing.T) {
	bot := &shopBot{guildID: "guild"}
	card := bot.orderCard(twoRedBullsOrder, 300, "ref")
	shown := card.Embeds
	click := func(button, user string) *discordgo.InteractionResponseData {
		return bot.respond(context.Background(), &discordgo.Interaction{
			Type:    discordgo.InteractionMessageComponent,
			GuildID: "guild",
			Data:    discordgo.MessageComponentInteractionData{CustomID: button},
			Message: &discordgo.Message{ID: "order", Embeds: shown},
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
	shown = click(takeOrderButton, "1").Embeds

	done := click(deliveredOrderButton, "2")
	if done.Content != "Commande de `Camille` livrée par <@1>" || len(done.Embeds) != 0 || len(done.Components) != 0 {
		t.Fatalf("response = %+v", done)
	}
}

func TestRefusingOrderRestoresStockOnlyOnce(t *testing.T) {
	const orderRef = "bde-test-ref"
	store := newTestStore(t, 3)
	if err := store.move(context.Background(), negated(twoRedBullsOrder.Items), "sale", orderRef); err != nil {
		t.Fatal(err)
	}
	bot := &shopBot{guildID: "guild", store: store}
	card := bot.orderCard(twoRedBullsOrder, 300, orderRef)
	interaction := &discordgo.Interaction{
		Type:    discordgo.InteractionMessageComponent,
		GuildID: "guild",
		Data:    discordgo.MessageComponentInteractionData{CustomID: refuseOrderPrefix + orderRef},
		Message: &discordgo.Message{ID: "order", Embeds: card.Embeds},
		Member:  &discordgo.Member{User: &discordgo.User{ID: "1"}},
	}

	for range 2 {
		response := bot.respond(context.Background(), interaction)
		if response == nil || response.Type != discordgo.InteractionResponseUpdateMessage {
			t.Fatalf("response = %+v, want original message update", response)
		}
		if response.Data.Content != "Commande de `Camille` refusée" || len(response.Data.Components) != 0 {
			t.Fatalf("response data = %+v", response.Data)
		}
	}
	assertLevel(t, store, "red-bull", 3)
}

func TestRefusingOnlinePaidOrderRefundsAndSaysSo(t *testing.T) {
	notifier := &testNotifier{}
	provider := &testPaymentProvider{paymentURL: "https://pay.example/checkout"}
	server := &checkoutServer{stock: newTestStore(t, 3), paymentProvider: provider, notifier: notifier, publicURL: "https://shop.example"}

	// a paid online order goes through settle, like in production
	if code := sendCheckout(t, server, onlineRedBulls).Code; code != http.StatusOK {
		t.Fatalf("checkout = %d, want 200", code)
	}
	token, err := server.stock.orderToken(context.Background(), "checkout-1")
	if err != nil {
		t.Fatal(err)
	}
	provider.paid = true
	if _, err := server.settle(context.Background(), token); err != nil {
		t.Fatal(err)
	}

	bot := &shopBot{guildID: "guild", store: server.stock, refunder: server}
	card := bot.orderCard(checkoutRequest{Name: "Camille", Room: "B12", PaymentMethod: "online", Items: twoRedBullsOrder.Items}, 300, token)
	interaction := &discordgo.Interaction{
		Type:    discordgo.InteractionMessageComponent,
		GuildID: "guild",
		Data:    discordgo.MessageComponentInteractionData{CustomID: refuseOrderPrefix + token},
		Message: &discordgo.Message{ID: "order", Embeds: card.Embeds},
		Member:  &discordgo.Member{User: &discordgo.User{ID: "1"}},
	}

	response := bot.respond(context.Background(), interaction)
	if response == nil || response.Type != discordgo.InteractionResponseUpdateMessage {
		t.Fatalf("response = %+v, want original message update", response)
	}
	if !strings.Contains(response.Data.Content, "remboursé") {
		t.Fatalf("response content = %q, want a refund confirmation", response.Data.Content)
	}
	if len(provider.refunds) != 1 {
		t.Fatalf("refunds = %v, want checkout-1 refunded once", provider.refunds)
	}

	// refusing again must not refund twice
	bot.respond(context.Background(), interaction)
	if len(provider.refunds) != 1 {
		t.Fatalf("refunds = %v, want a single refund", provider.refunds)
	}
}

func TestRefusingCashOrderDoesNotRefund(t *testing.T) {
	provider := &testPaymentProvider{}
	store := newTestStore(t, 3)
	if err := store.move(context.Background(), negated(twoRedBullsOrder.Items), "sale", "ref"); err != nil {
		t.Fatal(err)
	}
	bot := &shopBot{guildID: "guild", store: store, refunder: &checkoutServer{stock: store, paymentProvider: provider}}

	card := bot.orderCard(twoRedBullsOrder, 300, "ref")
	response := bot.respond(context.Background(), &discordgo.Interaction{
		Type:    discordgo.InteractionMessageComponent,
		GuildID: "guild",
		Data:    discordgo.MessageComponentInteractionData{CustomID: refuseOrderPrefix + "ref"},
		Message: &discordgo.Message{ID: "order", Embeds: card.Embeds},
		Member:  &discordgo.Member{User: &discordgo.User{ID: "1"}},
	})
	if response == nil || strings.Contains(response.Data.Content, "remboursé") {
		t.Fatalf("response = %+v, want no refund mention", response)
	}
	if len(provider.refunds) != 0 {
		t.Fatalf("refunds = %v, want none for cash", provider.refunds)
	}
}

func TestRefundFailureKeepsTheOrderCard(t *testing.T) {
	provider := &testPaymentProvider{refundErr: errors.New("SumUp down")}
	store := newTestStore(t, 3)
	if err := store.move(context.Background(), negated(twoRedBullsOrder.Items), "sale", "ref"); err != nil {
		t.Fatal(err)
	}
	server := &checkoutServer{stock: store, paymentProvider: provider}
	online := checkoutRequest{Name: "Camille", Room: "B12", PaymentMethod: "online", Items: twoRedBullsOrder.Items}
	held := heldOrder{Order: online, TotalCents: 300, CheckoutID: "checkout-1", Sent: true}
	if err := store.holdOrder(context.Background(), "ref", held, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	bot := &shopBot{guildID: "guild", store: store, refunder: server}
	card := bot.orderCard(online, 300, "ref")
	interaction := &discordgo.Interaction{
		Type:    discordgo.InteractionMessageComponent,
		GuildID: "guild",
		Data:    discordgo.MessageComponentInteractionData{CustomID: refuseOrderPrefix + "ref"},
		Message: &discordgo.Message{ID: "order", Embeds: card.Embeds},
		Member:  &discordgo.Member{User: &discordgo.User{ID: "1"}},
	}

	response := bot.respond(context.Background(), interaction)
	if response == nil || response.Data.Content != "Commande refusée, mais le remboursement a échoué. Rembourse l'acheteur depuis le tableau de bord SumUp, ou reclique sur Refuser pour réessayer." {
		t.Fatalf("response = %+v, want the refund failure reply", response)
	}

	// a second click retries the refund and then clears the card
	provider.refundErr = nil
	response = bot.respond(context.Background(), interaction)
	if response == nil || !strings.Contains(response.Data.Content, "remboursé") || len(response.Data.Components) != 0 {
		t.Fatalf("response = %+v, want the retry to confirm the refund", response)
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
