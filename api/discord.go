package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type orderNotifier interface {
	NotifyOrder(context.Context, checkoutRequest, int) error
}

type discordNotifier struct {
	webhookURL string
	client     *http.Client
}

func newDiscordNotifierFromEnv() (orderNotifier, error) {
	webhookURL := strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL"))
	if webhookURL == "" {
		return nil, nil
	}
	parsed, err := url.Parse(webhookURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "discord.com" || !strings.HasPrefix(parsed.Path, "/api/webhooks/") {
		return nil, errors.New("DISCORD_WEBHOOK_URL must be an https://discord.com/api/webhooks/ URL")
	}
	return &discordNotifier{webhookURL: webhookURL, client: &http.Client{Timeout: 5 * time.Second}}, nil
}

func (d *discordNotifier) NotifyOrder(ctx context.Context, order checkoutRequest, totalCents int) error {
	body, err := json.Marshal(map[string]any{
		"content": orderMessage(order, totalCents),
		// a buyer typing @everyone as a room must not ping anyone
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.webhookURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("create Discord request")
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := d.client.Do(request)
	if err != nil {
		// url.Error prints the webhook URL, which is a secret
		var urlError *url.Error
		if errors.As(err, &urlError) {
			err = urlError.Err
		}
		return fmt.Errorf("send Discord webhook: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("Discord returned HTTP %d", response.StatusCode)
	}
	return nil
}

func orderMessage(order checkoutRequest, totalCents int) string {
	payment := "espèces à la livraison"
	if order.PaymentMethod == "online" {
		payment = "en ligne, **à vérifier dans SumUp avant de livrer**"
	}

	var message strings.Builder
	fmt.Fprintf(&message, "**Nouvelle commande**\nNom : %s\nSalle : %s\n\n", literal(order.Name), literal(order.Room))
	for _, item := range order.Items {
		fmt.Fprintf(&message, "- %d x %s\n", item.Quantity, catalog[item.ProductID].name)
	}
	// splits the integer cents into euros and cents
	fmt.Fprintf(&message, "\nTotal : **%d,%02d €**\nPaiement : %s", totalCents/100, totalCents%100, payment)
	return message.String()
}

// renders buyer input as inline code so it cannot carry links or formatting
func literal(text string) string {
	return "`" + strings.ReplaceAll(text, "`", "'") + "`"
}
