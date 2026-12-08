package main

import (
	"context"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestBotButtonsChangeTheShop(t *testing.T) {
	bot := &shopBot{store: newTestStore(t, 0), guildID: "guild"}
	click := func(guild, id string) *discordgo.InteractionResponse {
		return bot.respond(context.Background(), &discordgo.Interaction{
			Type:    discordgo.InteractionMessageComponent,
			GuildID: guild,
			Data:    discordgo.MessageComponentInteractionData{CustomID: id},
		})
	}
	command := func(action string) *discordgo.InteractionResponse {
		data := discordgo.ApplicationCommandInteractionData{Name: shopCommandName}
		if action != "" {
			data.Options = []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: actionOption, Type: discordgo.ApplicationCommandOptionString, Value: action},
			}
		}
		return bot.respond(context.Background(), &discordgo.Interaction{
			Type:    discordgo.InteractionApplicationCommand,
			GuildID: "guild",
			Data:    data,
		})
	}
	assertOpen := func(want bool) {
		t.Helper()
		open, err := bot.store.isOpen(context.Background())
		if err != nil || open != want {
			t.Fatalf("open = %v (%v), want %v", open, err, want)
		}
	}

	if click("elsewhere", closeShopButton) != nil || click("guild", "other") != nil {
		t.Fatal("foreign clicks must be ignored")
	}
	assertOpen(true)

	response := click("guild", closeShopButton)
	if response.Type != discordgo.InteractionResponseUpdateMessage || response.Data.Embeds[0].Title != "Épicerie fermée" {
		t.Fatalf("response = %+v", response)
	}
	click("guild", closeShopButton)
	assertOpen(false)

	click("guild", openShopButton)
	assertOpen(true)

	if response := command(closeAction); response.Type != discordgo.InteractionResponseChannelMessageWithSource {
		t.Fatalf("command response = %+v", response)
	}
	assertOpen(false)

	if title := command("").Data.Embeds[0].Title; title != "Épicerie fermée" {
		t.Fatalf("status title = %q", title)
	}
	assertOpen(false)

	command(openAction)
	assertOpen(true)
}
