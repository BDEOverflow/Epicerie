package main

import (
	"context"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestBotButtonsChangeTheShop(t *testing.T) {
	bot := &shopBot{store: newTestStore(t, 0), channelID: "channel"}
	click := func(channel, id string) *discordgo.InteractionResponse {
		return bot.respond(context.Background(), &discordgo.Interaction{
			Type:      discordgo.InteractionMessageComponent,
			ChannelID: channel,
			Data:      discordgo.MessageComponentInteractionData{CustomID: id},
		})
	}
	assertOpen := func(want bool) {
		t.Helper()
		open, err := bot.store.isOpen(context.Background())
		if err != nil || open != want {
			t.Fatalf("open = %v (%v), want %v", open, err, want)
		}
	}

	if click("elsewhere", closeShopButton) != nil || click("channel", "other") != nil {
		t.Fatal("foreign clicks must be ignored")
	}
	assertOpen(true)

	response := click("channel", closeShopButton)
	if response.Type != discordgo.InteractionResponseUpdateMessage || response.Data.Embeds[0].Title != "Épicerie fermée" {
		t.Fatalf("response = %+v", response)
	}
	click("channel", closeShopButton)
	assertOpen(false)

	click("channel", openShopButton)
	assertOpen(true)
}
